package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A small made-up setup: a launcher with one mod of every kind.
var files = map[string]string{
	"g/Vodka/vodka.exe":                           "",
	"g/Vodka/ViceHook.dll":                        "",
	"g/Vodka/bbc_mods.dll":                        "",
	"g/Vodka/ViceHook.ini":                        "[keys]\r\nreload_key=145\r\n",
	"g/Vodka/mods.ini":                            "intimacy.enabled = 0\ncustom_radio.on = 1\n",
	"g/Vodka/intimacy-keys.ini":                   "# keys\nopen_modal = F5\nnext_stage = RightBracket, PageUp\nspend_time = None\n",
	"g/Vodka/mods/custom_radio.dll":               "",
	"g/Vodka/mods/NewMod.asi":                     "",
	"g/Vodka/mods/NewMod.ini":                     "[Main]\nMenuKey=F6\nSpeed=3\nOtherHotkey = 0x77\n",
	"g/Vodka/plugins/Kerosene.asi":                "",
	"g/Vodka/plugins/Kerosene/settings.ini":       "# Kerosene\r\nmenu_key=auto\r\nnoclip_key=F11\r\nghost_key=none\r\nfavorite_row_key==\r\nmenu_sound_volume=80\r\nkeybind.1=Ctrl+K|none|always|yes|Vehicle|Repair\r\n",
	"g/Vodka/plugins/GoreVI.asi":                  "",
	"g/Vodka/plugins/modmee.asi":                  "",
	"g/Vodka/plugins/modmee.ini":                  "; editor\neditor_key=F5\n",
	"g/Vodka/plugins/ProneRestored.asi":           "",
	"g/Vodka/plugins/ProneRestored.ini":           "[Experimental]\r\nHandgunStyle =\r\n",
	"g/Vodka/packages/superman/scripts/main.luau": "",
	"g/Vodka/scripts/.data/superman.json":         `{"binds":{"menu":77},"cfg":{"speed":0.85,"text":"a<b"}}`,
	"g/Vodka/scripts/agiis_euphoria.luau":         "",
	"g/Vodka/scripts/.data/agiis_euphoria.json":   `{"cfg":"force=1;menu_vk=112;version=8"}`,
	"g/Vodka/scripts/web_swing.luau":              "-- just_pressed(\"A\") in a comment\nif vise.input.just_pressed(\"F8\") then end\nif vise.input.pad_just_pressed(\"LB\") then end\nif vise.input.just_pressed(\"F9\") then end\n",
	"g/game/bindings.ini":                         "MoveUp = W\nA = Shift, Enter\nHorn = N\nAircraftFire = none\n",
	"roaming/app.skuza.vodka/data/1/settings.ini": "[picture]\nhdr = on\nfirst_person_key = f7\n\n[untested]\nx = on\n",
}

func setup(t *testing.T) (string, *State) {
	r := t.TempDir()
	for f, s := range files {
		p := filepath.Join(r, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("APPDATA", filepath.Join(r, "roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(r, "local"))
	config(t, r, "")
	st := loadState()
	st.Allowed = true
	return filepath.Join(r, "g"), st
}

func config(t *testing.T, r, mods string) {
	b, _ := json.Marshal(map[string]any{"paths": map[string]string{
		"larpExe": filepath.Join(r, "g", "Vodka", "vodka.exe"), "gameDir": filepath.Join(r, "g", "game"),
		"dataDir": filepath.Join(r, "roaming", "app.skuza.vodka", "data"), "bindings": filepath.Join(r, "g", "game", "bindings.ini"), "modsDir": mods}})
	if err := os.WriteFile(filepath.Join(r, "roaming", "app.skuza.vodka", "launcher-config.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func snap(r string) map[string][]byte {
	m := map[string][]byte{}
	filepath.Walk(r, func(p string, i os.FileInfo, e error) error {
		if e == nil && !i.IsDir() {
			m[p] = read(p)
		}
		return nil
	})
	return m
}

func same(t *testing.T, a, b map[string][]byte, what string) {
	t.Helper()
	for p, x := range a {
		if y, ok := b[p]; !ok || !bytes.Equal(x, y) {
			t.Errorf("%s: %s differs\n%q\n%q", what, p, x, y)
		}
	}
	for p := range b {
		if _, ok := a[p]; !ok {
			t.Errorf("%s: extra file %s", what, p)
		}
	}
}

func open(g string) []*Binding { return scan(openInstall(filepath.Join(g, "Vodka"), nil)) }

func find(t *testing.T, l []*Binding, mod, action string) *Binding {
	t.Helper()
	for _, b := range l {
		if b.Mod == mod && b.Action == action {
			return b
		}
	}
	t.Fatalf("%s: %s wasn't found", mod, action)
	return nil
}

func pick(b *Binding) []Combo {
	for _, v := range codecs[b.Codec].allowedList() {
		if (len(b.Combos) == 0 || b.Combos[0].VK != v) && v > 6 {
			return []Combo{{0, v}}
		}
	}
	return nil
}

func canChange(b *Binding) bool { return b.Fixed == "" && b.Codec != "vodkaFP" }

func TestReads(t *testing.T) {
	g, _ := setup(t)
	l := open(g)
	for _, w := range [][3]string{
		{"VODKA", "Performance overlay", "F9"}, {"Kerosene", "Open the menu", "F4"}, {"Kerosene", "Noclip", "F11"}, {"Kerosene", "Ghost observer", "None"},
		{"Kerosene", "Add or remove favorite", "="}, {"Kerosene", "Vehicle: Repair", "Ctrl + K"}, {"ViceHook", "Reload plugins", "Scroll Lock"}, {"Gore VI", "Emergency stop", "F11"},
		{"Superman", "Open its menu", "M"}, {"Agii's Euphoria", "Open its menu", "F1"}, {"Spider-Man Web Shooters", "Web shooters on / off", "F8"}, {"Spider-Man Web Shooters", "Swing camera", "F9"},
		{"Intimacy", "Next stage", "] or Page Up"}, {"Game controls", "A button", "Shift or Enter"}, {"New Mod", "Menu Key", "F6"}, {"New Mod", "Other Hotkey", "F8"},
	} {
		if got := combosName(find(t, l, w[0], w[1]).Combos); got != w[2] {
			t.Errorf("%s: %s is %s, not %s", w[0], w[1], got, w[2])
		}
	}
	if find(t, l, "Intimacy", "Open the menu").Off == "" || find(t, l, "Custom Radio", "Play / pause").Off != "" {
		t.Error("switched-off mods are wrong")
	}
}

// Every key, one at a time: change, read back, undo.
func TestEach(t *testing.T) {
	g, st := setup(t)
	before, n := snap(g), 0
	for _, b := range open(g) {
		if !canChange(b) {
			continue
		}
		n++
		want := pick(b)
		if err := st.change(open(g), []Change{{b.ID, want, b.Raw}}); err != nil {
			t.Errorf("%s: %s: %v", b.Mod, b.Action, err)
			continue
		}
		if got := find(t, open(g), b.Mod, b.Action).Combos; len(got) != 1 || got[0] != want[0] {
			t.Errorf("%s: %s: wanted %v, got %v", b.Mod, b.Action, want, got)
		}
		if _, _, err := st.undoLast(); err != nil {
			t.Error(err)
		}
	}
	if n < 40 {
		t.Error("only", n, "keys")
	}
	same(t, before, snap(g), "undo")
}

// Everything twice, with the game changing another setting in between, then revert all.
func TestRevertAll(t *testing.T) {
	g, st := setup(t)
	before := snap(g)
	for range 2 {
		var cs []Change
		l := open(g)
		for _, b := range l {
			if canChange(b) {
				cs = append(cs, Change{b.ID, pick(b), b.Raw})
			}
		}
		if err := st.change(l, cs); err != nil {
			t.Fatal(err)
		}
	}
	k := filepath.Join(g, "Vodka", "plugins", "Kerosene", "settings.ini")
	vol := func(b []byte) []byte { return bytes.Replace(b, []byte("volume=80"), []byte("volume=33"), 1) }
	os.WriteFile(k, vol(read(k)), 0o644)
	if _, skipped, err := loadState().revertAll(); err != nil || len(skipped) > 0 {
		t.Fatal(err, skipped)
	}
	before[k] = vol(before[k])
	same(t, before, snap(g), "revert")
}

func TestSafety(t *testing.T) {
	g, st := setup(t)
	b := find(t, open(g), "Kerosene", "Noclip")
	for _, bad := range []Combo{{0, 116}, {0, 87}, {modCtrl, 72}} { // kept by VODKA, not accepted, no combinations
		if st.change(open(g), []Change{{b.ID, []Combo{bad}, b.Raw}}) == nil {
			t.Error("took", bad)
		}
	}
	if st.change(open(g), []Change{{b.ID, []Combo{{0, 72}}, "other"}}) == nil {
		t.Error("overwrote a key changed elsewhere")
	}
	// one file of the batch can't be written: the other is put back
	before := snap(g)
	w := find(t, open(g), "Spider-Man Web Shooters", "Swing camera")
	os.Mkdir(w.File+".hkm-tmp", 0o755)
	if st.change(open(g), []Change{{b.ID, []Combo{{0, 72}}, b.Raw}, {w.ID, []Combo{{0, 74}}, w.Raw}}) == nil {
		t.Error("should fail")
	}
	os.Remove(w.File + ".hkm-tmp")
	same(t, before, snap(g), "rollback")
	if len(st.Entries)+len(st.Saves) != 0 {
		t.Error("history kept after a failure")
	}
	// the mod is updated after a change: its new script is left alone
	if err := st.change(open(g), []Change{{w.ID, []Combo{{0, 74}}, w.Raw}}); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(w.File, before[w.File], 0o644)
	if _, skipped, err := st.revertAll(); err != nil || len(skipped) != 1 {
		t.Error("updated script", skipped, err)
	}
	same(t, before, snap(g), "updated")
}

func TestNothingBeforeConsent(t *testing.T) {
	g, st := setup(t)
	st.Allowed = false
	before := snap(filepath.Dir(g))
	b := find(t, open(g), "Kerosene", "Noclip")
	if st.change(open(g), []Change{{b.ID, []Combo{{0, 72}}, b.Raw}}) == nil {
		t.Error("wrote without being allowed to")
	}
	same(t, before, snap(filepath.Dir(g)), "consent")
}

func TestModsFolder(t *testing.T) {
	g, _ := setup(t)
	r, root := filepath.Dir(g), filepath.Join(g, "Vodka")
	other := filepath.Join(g, "Else", "MyMods")
	os.MkdirAll(other, 0o755)
	for _, n := range []string{"Kerosene.asi", "Kerosene"} {
		if err := os.Rename(filepath.Join(root, "plugins", n), filepath.Join(other, n)); err != nil {
			t.Fatal(err)
		}
	}
	has := func(own map[string]string) bool {
		for _, b := range scan(openInstall(root, own)) {
			if b.Mod == "Kerosene" {
				return true
			}
		}
		return false
	}
	if has(nil) {
		t.Error("found a mod that isn't there")
	}
	if !has(map[string]string{"mods": other}) {
		t.Error("a folder picked by hand isn't used")
	}
	config(t, r, other)
	if !has(nil) {
		t.Error("the folder VODKA lists isn't used")
	}
	config(t, r, filepath.Join(r, "gone", "mods"))
	if in := openInstall(root, nil); in.Places[1].Path != filepath.Join(root, "mods") {
		t.Error("an old folder is still used", in.Mods)
	}
	old := filepath.Join(g, "Old")
	os.MkdirAll(filepath.Join(old, "mods"), 0o755)
	os.WriteFile(filepath.Join(old, "vodka.exe"), nil, 0o644)
	config(t, r, filepath.Join(old, "mods"))
	if in := openInstall(root, nil); in.Places[1].Path != filepath.Join(root, "mods") {
		t.Error("took the mods of another launcher", in.Mods)
	}
}

func TestSearch(t *testing.T) {
	h := t.TempDir()
	for _, f := range []string{"Desktop/Games/Vodka/vodka.exe", "Downloads/larp/bin/larp.exe", "AppData/Local/x/larp.exe"} {
		p := filepath.Join(h, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
	}
	if r := searchIn(h, nil); len(r) != 2 {
		t.Error(r)
	}
}

// The same mod in two launchers: changes stay apart, and both come back.
func TestTwoLaunchers(t *testing.T) {
	g, st := setup(t)
	for f, b := range snap(filepath.Join(g, "Vodka")) {
		rel, _ := filepath.Rel(filepath.Join(g, "Vodka"), f)
		p := filepath.Join(g, "Two", rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, b, 0o644)
	}
	before := snap(g)
	for i, r := range []string{"Vodka", "Two"} {
		l := scan(openInstall(filepath.Join(g, r), nil))
		b := find(t, l, "Kerosene", "Noclip")
		if err := st.change(l, []Change{{b.ID, []Combo{{0, 72 + i}}, b.Raw}}); err != nil {
			t.Fatal(err)
		}
	}
	if x, _, err := loadState().revertAll(); err != nil || x != 2 {
		t.Error(x, err)
	}
	same(t, before, snap(g), "two launchers")
}
