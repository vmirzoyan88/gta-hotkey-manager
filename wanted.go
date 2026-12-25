package main

import (
	"embed"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

//go:embed fonts/archivo.woff fonts/archivo-title.woff
var webFonts embed.FS

// show draws the favorites on the screen that is in use.
func (a *app) show() error {
	x, y, w, h := activeScreen()
	m, dx, dy := drawOverlay(favorites(a.list, a.st.Prefs.Favorites), a.st.Prefs.Hotkey, a.st.Prefs.Small, w, h)
	if !showOverlay(m, x+dx, y+dy) {
		return errors.New("Windows didn't show the overlay")
	}
	return nil
}

// toggle runs when the hotkey is pressed.
func (a *app) toggle() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if overlayVisible() {
		hideOverlay()
		return
	}
	a.rescan() // keys may have been changed in a mod's own menu
	a.show()
}

// open brings the window back.
func (a *app) open() {
	a.mu.Lock()
	there := a.conns > 0
	a.mu.Unlock()
	if there && raiseWindow() {
		return
	}
	a.mu.Lock()
	a.last = time.Now()
	a.mu.Unlock()
	if err := openWindow(a.url); err != nil {
		message("The window couldn't be opened: " + err.Error())
	}
}

func (a *app) quit() {
	a.mu.Lock()
	a.stop = true
	a.mu.Unlock()
}

func (a *app) wanted(mux *http.ServeMux) {
	mux.HandleFunc("GET /fonts/{name}", func(w http.ResponseWriter, r *http.Request) {
		b, err := webFonts.ReadFile("fonts/" + r.PathValue("name"))
		if r.Host != a.host || err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "font/woff")
		w.Write(b)
	})
	keep := func() (map[string]any, error) {
		if a.st.Own || a.st.Allowed {
			if err := a.st.save(); err != nil {
				return nil, err
			}
		}
		if overlayVisible() {
			return nil, a.show()
		}
		return nil, nil
	}
	mux.HandleFunc("POST /api/own", a.guard(func(r *http.Request) (map[string]any, error) {
		a.st.Own = true
		if err := a.st.save(); err != nil {
			a.st.Own = false
			return nil, err
		}
		return nil, nil
	}))
	mux.HandleFunc("POST /api/star", a.guard(func(r *http.Request) (map[string]any, error) {
		var q struct {
			ID string
			On bool
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.ID == "" || len(a.st.Prefs.Favorites) > 2000 {
			return nil, errors.New("bad request")
		}
		l := []string{}
		for _, id := range a.st.Prefs.Favorites {
			if id != q.ID {
				l = append(l, id)
			}
		}
		if q.On {
			l = append(l, q.ID)
		}
		a.st.Prefs.Favorites = l
		return keep()
	}))
	mux.HandleFunc("POST /api/hotkey", a.guard(func(r *http.Request) (map[string]any, error) {
		var c Combo
		if json.NewDecoder(r.Body).Decode(&c) != nil {
			return nil, errors.New("bad request")
		}
		if why := hotkeyProblem(c); why != "" {
			return nil, errors.New(why)
		}
		if !setHotkey(c) {
			a.taken = !setHotkey(a.st.Prefs.Hotkey)
			return nil, errors.New(comboName(c) + " is already taken by another program")
		}
		a.st.Prefs.Hotkey, a.taken = c, false
		return keep()
	}))
	mux.HandleFunc("POST /api/look", a.guard(func(r *http.Request) (map[string]any, error) {
		q := struct{ Small, Leave bool }{a.st.Prefs.Small, a.st.Prefs.Leave}
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			return nil, errors.New("bad request")
		}
		a.st.Prefs.Small, a.st.Prefs.Leave = q.Small, q.Leave
		return keep()
	}))
	mux.HandleFunc("POST /api/overlay", a.guard(func(r *http.Request) (map[string]any, error) {
		if overlayVisible() {
			hideOverlay()
			return nil, nil
		}
		return nil, a.show()
	}))
}
