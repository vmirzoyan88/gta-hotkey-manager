package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	appName = "GTA VI Hotkey Manager"
	version = "2.0"
)

//go:embed ui.html
var page string

type app struct {
	mu     sync.Mutex
	st     *State
	list   []*Binding
	in     Install
	roots  []string
	token  string
	host   string
	conns  int
	last   time.Time
	opened bool
	taken  bool // another program has the Most Wanted hotkey
	told   bool // the message about staying ready was shown
	stop   bool
	url    string
}

func (a *app) rescan() {
	if a.in.Root != "" {
		a.in = openInstall(a.in.Root, a.st.Places[strings.ToLower(a.in.Root)])
		a.list = scan(a.in)
	} else {
		a.list = nil
	}
	for _, b := range a.list {
		if e := a.st.Entries[b.ID]; e != nil {
			b.Original, b.Changed = e.Shown, true
		}
	}
}

func (a *app) view(extra map[string]any) map[string]any {
	type cd struct {
		Allowed []int          `json:"allowed"`
		Not     map[int]string `json:"not"`
		Mods    bool           `json:"mods"`
		Max     int            `json:"max"`
		None    bool           `json:"none"`
	}
	cds := map[string]cd{}
	for _, b := range a.list {
		if c := codecs[b.Codec]; c != nil {
			not := c.Not
			if not == nil {
				not = map[int]string{}
			}
			cds[b.Codec] = cd{c.allowedList(), not, c.Mods, c.Max, !c.NoNone}
		}
	}
	files := map[string]bool{}
	for _, b := range a.list {
		if b.Fixed == "" && b.File != "" {
			files[filepath.Dir(b.File)] = true
		}
	}
	dirs := []string{}
	for d := range files {
		dirs = append(dirs, d)
	}
	roots := a.roots
	if roots == nil {
		roots = []string{}
	}
	list := a.list
	if list == nil {
		list = []*Binding{}
	}
	places := a.in.Places
	if places == nil {
		places = []Place{}
	}
	hist := []map[string]string{}
	for id, e := range a.st.Entries {
		hist = append(hist, map[string]string{"id": id, "mod": e.Mod, "action": e.Action, "shown": e.Shown, "file": e.Loc.File})
	}
	sort.Slice(hist, func(i, j int) bool { return hist[i]["id"] < hist[j]["id"] })
	m := map[string]any{"version": version, "bindings": list, "codecs": cds, "names": display, "root": a.in.Root, "roots": roots, "allowed": a.st.Allowed,
		"dataDir": dataDir(), "dirs": dirs, "running": runningGame(), "places": places, "ready": a.st.Ready, "history": hist, "exe": a.in.Exe, "changed": len(a.st.Entries), "saves": len(a.st.Saves),
		"prefs": a.st.Prefs, "own": a.st.Own || a.st.Allowed, "taken": a.taken, "showing": overlayVisible()}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func (a *app) guard(h func(r *http.Request) (map[string]any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host || r.Header.Get("X-Token") != a.token {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		extra, err := h(r)
		if err != nil {
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(a.view(extra))
	}
}

func (a *app) closed() error {
	if g := runningGame(); g != "" {
		return fmt.Errorf("%s is running. Close the game and its launcher first, because they write some of these files themselves", g)
	}
	if !a.st.Allowed {
		return errors.New("saving hasn't been allowed yet")
	}
	return nil
}

func (a *app) addRoots(ps ...string) {
	for _, p := range ps {
		have := false
		for _, x := range a.roots {
			have = have || samePath(x, p)
		}
		if !have {
			a.roots = append(a.roots, p)
		}
	}
}

func listDir(p string) map[string]any {
	type item struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}
	dirs, marks := []item{}, []string{}
	m := map[string]any{"path": "", "up": "", "error": ""}
	if p == "" {
		if h := homeDir(); h != "" {
			for _, n := range []string{"Desktop", "Downloads", "Documents"} {
				if d := filepath.Join(h, n); isDir(d) {
					dirs = append(dirs, item{n, d})
				}
			}
		}
		for _, d := range drives() {
			dirs = append(dirs, item{d, d})
		}
	} else {
		p = filepath.Clean(p)
		m["path"] = p
		if u := filepath.Dir(p); u != p {
			m["up"] = u
		}
		es, err := os.ReadDir(p)
		if err != nil {
			m["error"] = "This folder can't be opened."
		}
		for _, e := range es {
			n := e.Name()
			if isDir(filepath.Join(p, n)) {
				if n[0] != '$' {
					dirs = append(dirs, item{n, filepath.Join(p, n)})
				}
				continue
			}
			switch strings.ToLower(n) {
			case "vodka.exe", "victory.exe", "larp.exe", "bindings.ini", "settings.ini":
				marks = append(marks, n)
			}
		}
	}
	m["dirs"], m["marks"] = dirs, marks
	return m
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host || r.URL.Query().Get("t") != a.token {
			http.Error(w, "Open "+appName+".exe instead.", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		fmt.Fprint(w, page)
	})
	// The window keeps this open; when it is gone, the program ends.
	mux.HandleFunc("GET /alive", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host || r.URL.Query().Get("t") != a.token {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		a.mu.Lock()
		a.conns++
		a.opened = true
		a.mu.Unlock()
		defer func() {
			a.mu.Lock()
			a.conns--
			a.last = time.Now()
			a.mu.Unlock()
		}()
		f, _ := w.(http.Flusher)
		for {
			if _, err := fmt.Fprint(w, ": hi\n\n"); err != nil {
				return
			}
			if f != nil {
				f.Flush()
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	})
	mux.HandleFunc("POST /api/scan", a.guard(func(r *http.Request) (map[string]any, error) {
		a.rescan()
		return nil, nil
	}))
	// Picks a launcher, or one of its folders by hand. An empty path goes back to what was found.
	mux.HandleFunc("POST /api/place", a.guard(func(r *http.Request) (map[string]any, error) {
		var q struct{ Key, Path string }
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			return nil, errors.New("bad request")
		}
		p := strings.Trim(strings.TrimSpace(q.Path), `"`)
		if p != "" {
			p = filepath.Clean(p)
			if !filepath.IsAbs(p) || !isDir(p) {
				return nil, errors.New("that folder doesn't exist")
			}
		}
		switch q.Key {
		case "root":
			if runnerIn(p) == "" {
				es, _ := os.ReadDir(p)
				for _, e := range es { // one folder too high is an easy mistake
					if s := filepath.Join(p, e.Name()); e.IsDir() && runnerIn(s) != "" {
						p = s
						break
					}
				}
			}
			if p == "" || runnerIn(p) == "" {
				return nil, errors.New("there is no vodka.exe, victory.exe or larp.exe in that folder")
			}
			a.in.Root, a.st.Root = p, p
			a.addRoots(p)
		case "mods", "controls", "settings":
			if a.in.Root == "" {
				return nil, errors.New("pick the launcher first")
			}
			if f := map[string]string{"controls": "bindings.ini", "settings": "settings.ini"}[q.Key]; p != "" && f != "" && !exists(filepath.Join(p, f)) {
				return nil, fmt.Errorf("there is no %s in that folder", f)
			}
			k := strings.ToLower(a.in.Root)
			if a.st.Places[k] == nil {
				a.st.Places[k] = map[string]string{}
			}
			a.st.Places[k][q.Key] = p
			if p == "" {
				delete(a.st.Places[k], q.Key)
			}
		default:
			return nil, errors.New("bad request")
		}
		a.rescan()
		if a.st.Allowed || a.st.Own {
			return nil, a.st.save()
		}
		return nil, nil
	}))
	mux.HandleFunc("POST /api/ready", a.guard(func(r *http.Request) (map[string]any, error) {
		a.st.Ready, a.st.Root = true, a.in.Root
		if a.st.Allowed || a.st.Own {
			return nil, a.st.save()
		}
		return nil, nil
	}))
	mux.HandleFunc("POST /api/search", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host || r.Header.Get("X-Token") != a.token {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		got := searchPC() // without holding the lock: this one is slow
		a.guard(func(*http.Request) (map[string]any, error) {
			a.addRoots(got...)
			if a.in.Root == "" && len(a.roots) > 0 {
				a.in.Root = a.roots[0]
			}
			a.rescan()
			return map[string]any{"searched": len(got)}, nil
		})(w, r)
	})
	// The folder picker: what is inside a folder.
	mux.HandleFunc("POST /api/dir", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host || r.Header.Get("X-Token") != a.token {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		var q struct{ Path string }
		json.NewDecoder(r.Body).Decode(&q)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(listDir(strings.Trim(strings.TrimSpace(q.Path), `"`)))
	})
	mux.HandleFunc("POST /api/allow", a.guard(func(r *http.Request) (map[string]any, error) {
		a.st.Allowed, a.st.Root = true, a.in.Root
		if err := a.st.save(); err != nil {
			a.st.Allowed = false
			return nil, err
		}
		return nil, nil
	}))
	mux.HandleFunc("POST /api/save", a.guard(func(r *http.Request) (map[string]any, error) {
		var q struct{ Changes []Change }
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			return nil, errors.New("bad request")
		}
		if err := a.closed(); err != nil {
			return nil, err
		}
		a.rescan()
		if err := a.st.change(a.list, q.Changes); err != nil {
			return nil, err
		}
		a.rescan()
		return nil, nil
	}))
	back := func(do func() (int, []string, error)) http.HandlerFunc {
		return a.guard(func(r *http.Request) (map[string]any, error) {
			if err := a.closed(); err != nil {
				return nil, err
			}
			n, skipped, err := do()
			if err != nil {
				return nil, err
			}
			a.rescan()
			return map[string]any{"reverted": n, "skipped": skipped}, nil
		})
	}
	mux.HandleFunc("POST /api/undo", back(func() (int, []string, error) { return a.st.undoLast() }))
	mux.HandleFunc("POST /api/revert", back(func() (int, []string, error) { return a.st.revertAll() }))
	mux.HandleFunc("POST /api/backups", a.guard(func(r *http.Request) (map[string]any, error) {
		d := filepath.Join(dataDir(), "backups")
		if !isDir(d) {
			return nil, errors.New("there are no backups yet. They are made when you save")
		}
		openFolder(d)
		return nil, nil
	}))
	a.wanted(mux)
	return mux
}

func main() {
	if !firstInstance() {
		if !wakeOther() {
			message(appName + " is already open.")
		}
		return
	}
	a := &app{st: loadState(), last: time.Now()}
	a.roots = findRoots(a.st.Root)
	if len(a.roots) > 0 {
		a.in.Root = a.roots[0]
	}
	a.rescan()
	t := make([]byte, 24)
	rand.Read(t)
	a.token = hex.EncodeToString(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		message("The window couldn't be opened: " + err.Error())
		return
	}
	a.host = ln.Addr().String()
	a.url = "http://" + a.host + "/?t=" + a.token
	go http.Serve(ln, a.routes())
	over := startOverlay(a.toggle, a.open, a.quit)
	a.mu.Lock()
	a.taken = !over || !setHotkey(a.st.Prefs.Hotkey)
	a.mu.Unlock()
	defer stopOverlay()
	if os.Getenv("HKM_TEST") != "" {
		fmt.Println(a.url)
	} else if err := openWindow(a.url); err != nil {
		message("The window couldn't be opened: " + err.Error())
		return
	}
	for {
		time.Sleep(time.Second)
		a.mu.Lock()
		end, clean, tell := a.tick(over)
		a.mu.Unlock()
		if tell {
			stillHere()
		}
		if clean {
			cleanWindow()
		}
		if end {
			return
		}
	}
}

// tick decides once a second whether the program goes on: end it, tidy up after a closed window, tell the person it stays.
func (a *app) tick(over bool) (end, clean, tell bool) {
	if a.stop {
		return true, true, false
	}
	idle := time.Since(a.last)
	if a.conns > 0 || (a.opened && idle < 4*time.Second) {
		return
	}
	stay := over && !a.taken && !a.st.Prefs.Leave && len(a.st.Prefs.Favorites) > 0
	if !a.opened { // no window: either it never came up, or the program is waiting for the hotkey
		return !stay && idle > 90*time.Second, false, false
	}
	a.opened = false
	if !stay {
		return true, true, false
	}
	tell, a.told = !a.told, true
	return false, true, tell
}
