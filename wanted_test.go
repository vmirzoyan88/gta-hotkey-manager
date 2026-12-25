//go:build !windows

package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func call(t *testing.T, a *app, p string, body any, want int) map[string]any {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", "/api/"+p, bytes.NewReader(b))
	r.Host = a.host
	r.Header.Set("X-Token", a.token)
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: %d %s", p, b, w.Code, w.Body)
	}
	m := map[string]any{}
	json.Unmarshal(w.Body.Bytes(), &m)
	return m
}

func TestWanted(t *testing.T) {
	g, st := setup(t)
	st.Allowed = false
	st.Prefs.fix()
	a := &app{st: st, token: "t", host: "h", last: time.Now()}
	a.in = openInstall(filepath.Join(g, "Vodka"), nil)
	a.rescan()
	if len(a.list) == 0 {
		t.Fatal("nothing found")
	}
	before := snap(filepath.Dir(g))
	b := find(t, a.list, "Kerosene", "Noclip")
	call(t, a, "star", map[string]any{"id": b.ID, "on": true}, 200)
	same(t, before, snap(filepath.Dir(g)), "a star without permission")
	call(t, a, "own", nil, 200)
	call(t, a, "star", map[string]any{"id": b.ID, "on": true}, 200)
	if l := loadState().Prefs.Favorites; len(l) != 1 || l[0] != b.ID {
		t.Fatal("favorite not kept", l)
	}
	if st.change(a.list, []Change{{b.ID, []Combo{{0, 72}}, b.Raw}}) == nil {
		t.Fatal("keeping favorites must not allow changing mods")
	}
	f := favorites(a.list, st.Prefs.Favorites)
	if len(f) != 1 || f[0].mod != "Kerosene" || f[0].action != "Noclip" || combosName(f[0].combos) != combosName(b.Combos) {
		t.Fatal(f)
	}
	// the hotkey
	for _, bad := range []Combo{{0, 'G'}, {modShift, 'G'}, {modCtrl, 17}, {0, 27}, {0, 123}, {modAlt, 115}, {0, wheelUp}, {9, 65}, {modCtrl, 1}} {
		call(t, a, "hotkey", bad, 400)
	}
	fake.taken = Combo{modCtrl, 'J'}
	call(t, a, "hotkey", fake.taken, 400)
	if fake.key != defaultHotkey || st.Prefs.Hotkey != defaultHotkey {
		t.Fatal("the old hotkey must come back", fake.key)
	}
	call(t, a, "hotkey", Combo{0, 118}, 200)
	if loadState().Prefs.Hotkey != (Combo{0, 118}) || fake.key != (Combo{0, 118}) {
		t.Fatal("hotkey not kept")
	}
	// showing and hiding
	hideOverlay()
	a.toggle()
	big := fake.img.Rect
	call(t, a, "look", map[string]any{"small": true}, 200)
	if !overlayVisible() || fake.img.Rect == big || !loadState().Prefs.Small {
		t.Fatal("size switch")
	}
	a.toggle()
	if overlayVisible() {
		t.Fatal("still there")
	}
	call(t, a, "star", map[string]any{"id": b.ID, "on": false}, 200)
	if len(loadState().Prefs.Favorites) != 0 {
		t.Fatal("star not removed")
	}
}
