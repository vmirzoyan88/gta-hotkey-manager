package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Entry struct { // what a key was before this tool first touched it
	Loc     Loc    `json:"loc"`
	Mod     string `json:"mod"`
	Action  string `json:"action"`
	Raw     string `json:"raw"`
	Present bool   `json:"present"`
	Shown   string `json:"shown"`
	Last    string `json:"last"` // what this tool wrote last
	Made    bool   `json:"made,omitempty"`
}
type Step struct {
	ID          string `json:"id"`
	Loc         Loc    `json:"loc"`
	From, To    string
	WasPresent  bool
	Mod, Action string
}
type Save struct {
	Time  string `json:"time"`
	Steps []Step `json:"steps"`
}
type State struct {
	Allowed bool                         `json:"allowed"`
	Own     bool                         `json:"own,omitempty"` // may keep its own settings, but not change mods
	Root    string                       `json:"root"`
	Ready   bool                         `json:"ready"`            // the folders were looked at and found right
	Places  map[string]map[string]string `json:"places,omitempty"` // folders picked by hand, per launcher
	Entries map[string]*Entry            `json:"entries"`
	Saves   []Save                       `json:"saves"`
	Prefs   Prefs                        `json:"prefs"`
}

func dataDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "GTA Hotkey Manager")
}

func loadState() *State {
	st := &State{Entries: map[string]*Entry{}}
	json.Unmarshal(read(filepath.Join(dataDir(), "state.json")), st)
	st.fix()
	return st
}

// fix fills in what an empty or older file leaves out. Version 1.0 named keys without their full folder.
func (st *State) fix() {
	es := map[string]*Entry{}
	for _, e := range st.Entries {
		if e != nil {
			es[e.Loc.id()] = e
		}
	}
	st.Entries = es
	for i := range st.Saves {
		for j := range st.Saves[i].Steps {
			p := &st.Saves[i].Steps[j]
			p.ID = p.Loc.id()
		}
	}
	if st.Places == nil {
		st.Places = map[string]map[string]string{}
	}
	st.Prefs.fix()
}

func (st *State) save() error {
	if !st.Allowed && !st.Own {
		return errors.New("saving hasn't been allowed yet")
	}
	if err := os.MkdirAll(dataDir(), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(st, "", "  ")
	return writeFile(filepath.Join(dataDir(), "state.json"), b)
}

type edit struct {
	id      string
	loc     Loc
	raw     string
	present bool
}

// apply writes a batch. Every file is copied to the backup folder first, and if anything fails the files already written are put back.
func (st *State) apply(edits []edit, undo bool) error {
	files := map[string][]byte{}
	before := map[string][]byte{}
	missing := map[string]bool{}
	var order []string
	for _, e := range edits {
		f := e.loc.File
		if _, ok := files[f]; !ok {
			b, err := os.ReadFile(f)
			if errors.Is(err, os.ErrNotExist) && (e.loc.Create || undo) {
				missing[f] = true
			} else if err != nil {
				return fmt.Errorf("can't read %s: %w", filepath.Base(f), err)
			}
			files[f], before[f] = b, b
			order = append(order, f)
		}
		if missing[f] && !e.present {
			continue
		}
		nb, err := setRaw(files[f], e.loc, e.raw, e.present)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(f), err)
		}
		got, ok, err := getRaw(nb, e.loc)
		if err != nil || ok != e.present || (ok && got != e.raw) {
			return fmt.Errorf("%s: the change didn't check out, nothing was written", filepath.Base(f))
		}
		files[f] = nb
	}
	bdir := filepath.Join(dataDir(), "backups", time.Now().Format("2006-01-02_150405.000"))
	for i, f := range order {
		if missing[f] {
			continue
		}
		if err := os.MkdirAll(bdir, 0o755); err != nil {
			return fmt.Errorf("can't make the backup folder: %w", err)
		}
		if err := writeFile(filepath.Join(bdir, fmt.Sprintf("%02d_%s", i+1, filepath.Base(f))), before[f]); err != nil {
			return fmt.Errorf("can't make a backup, nothing was changed: %w", err)
		}
	}
	made := map[string]bool{}
	for _, e := range st.Entries {
		if e.Made {
			made[e.Loc.File] = true
		}
	}
	for i, f := range order {
		if string(files[f]) == string(before[f]) {
			continue
		}
		var err error
		if undo && made[f] && !strings.Contains(string(files[f]), "=") {
			err = os.Remove(f) // this tool made the file, and nothing is left in it
		} else {
			err = writeFile(f, files[f])
		}
		if err != nil {
			for _, g := range order[:i] {
				if missing[g] {
					os.Remove(g)
				} else {
					writeFile(g, before[g])
				}
			}
			if errors.Is(err, os.ErrPermission) {
				return fmt.Errorf("Windows didn't allow changing %s. Close the game and its launcher, or run this tool as administrator. Nothing was changed", filepath.Base(f))
			}
			return fmt.Errorf("%s couldn't be written, nothing was changed: %w", filepath.Base(f), err)
		}
	}
	return nil
}

type Change struct {
	ID     string  `json:"id"`
	Combos []Combo `json:"combos"`
	Was    string  `json:"was"` // the text the window saw, so a change made elsewhere isn't overwritten
}

func (st *State) change(list []*Binding, cs []Change) error {
	if !st.Allowed {
		return errors.New("saving hasn't been allowed yet")
	}
	by := map[string]*Binding{}
	for _, b := range list {
		by[b.ID] = b
	}
	var edits []edit
	sv := Save{Time: time.Now().Format(time.RFC3339)}
	fresh := map[string]*Entry{}
	for _, c := range cs {
		b := by[c.ID]
		if b == nil || b.Fixed != "" || b.Codec == "" {
			return errors.New("one of these keys can't be changed any more, scan again")
		}
		if b.Raw != c.Was {
			return fmt.Errorf("%s: %s was changed by something else in the meantime. Scan again", b.Mod, b.Action)
		}
		raw, err := codecs[b.Codec].format(c.Combos)
		if err != nil {
			return fmt.Errorf("%s: %s: %w", b.Mod, b.Action, err)
		}
		if raw == b.Raw && b.Present {
			continue
		}
		edits = append(edits, edit{b.ID, b.loc, raw, true})
		sv.Steps = append(sv.Steps, Step{ID: b.ID, Loc: b.loc, From: b.Raw, To: raw, WasPresent: b.Present, Mod: b.Mod, Action: b.Action})
		if st.Entries[b.ID] == nil {
			shown := combosName(b.Combos)
			if b.Auto && len(b.Combos) > 0 {
				shown += " (automatic)"
			}
			fresh[b.ID] = &Entry{Loc: b.loc, Mod: b.Mod, Action: b.Action, Raw: b.Raw, Present: b.Present, Shown: shown, Made: !exists(b.loc.File)}
		}
	}
	if len(edits) == 0 {
		return nil
	}
	// The history is written before the mods' files: a crash in between can only leave history that is not needed.
	old, _ := json.Marshal(st)
	for id, e := range fresh {
		st.Entries[id] = e
	}
	for _, e := range edits {
		st.Entries[e.id].Last = e.raw
	}
	st.Saves = append(st.Saves, sv)
	if len(st.Saves) > 50 {
		st.Saves = st.Saves[len(st.Saves)-50:]
	}
	back := func(err error) error {
		*st = State{}
		json.Unmarshal(old, st)
		st.fix()
		st.save()
		return err
	}
	if err := st.save(); err != nil {
		return back(err)
	}
	if err := st.apply(edits, false); err != nil {
		return back(err)
	}
	st.tidy()
	return st.save()
}

// safe leaves out script keys that are no longer what this tool wrote: a mod update has replaced the script, so there is nothing to put back.
func safe(l Loc, last string) (ok bool) {
	if l.Kind != "luau" {
		return exists(l.File) || l.Create
	}
	cur, _, err := getRaw(read(l.File), l)
	return err == nil && cur == last
}

func (st *State) undoLast() (int, []string, error) {
	if len(st.Saves) == 0 {
		return 0, nil, errors.New("there is nothing to undo")
	}
	sv := st.Saves[len(st.Saves)-1]
	var edits []edit
	var skipped []string
	for _, p := range sv.Steps {
		if !safe(p.Loc, p.To) {
			skipped = append(skipped, p.Mod+": "+p.Action)
			continue
		}
		edits = append(edits, edit{p.ID, p.Loc, p.From, p.WasPresent})
	}
	if err := st.apply(edits, true); err != nil {
		return 0, nil, err
	}
	st.Saves = st.Saves[:len(st.Saves)-1]
	for _, e := range edits {
		if x := st.Entries[e.id]; x != nil {
			x.Last = e.raw
		}
	}
	st.tidy()
	return len(edits), skipped, st.save()
}

func (st *State) revertAll() (int, []string, error) {
	var edits []edit
	var skipped []string
	for id, e := range st.Entries {
		if !safe(e.Loc, e.Last) {
			skipped = append(skipped, e.Mod+": "+e.Action)
			continue
		}
		edits = append(edits, edit{id, e.Loc, e.Raw, e.Present})
	}
	if err := st.apply(edits, true); err != nil {
		return 0, nil, err
	}
	st.Entries, st.Saves = map[string]*Entry{}, nil
	return len(edits), skipped, st.save()
}

// tidy forgets keys that are back to what they were.
func (st *State) tidy() {
	for id, e := range st.Entries {
		cur, ok, err := getRaw(read(e.Loc.File), e.Loc)
		if err == nil && ok == e.Present && cur == e.Raw {
			delete(st.Entries, id)
		}
	}
}
