package main

import (
	"testing"
	"time"
)

func TestStayReady(t *testing.T) {
	st := &State{}
	st.fix()
	old := time.Now().Add(-10 * time.Second)
	run := func(a *app) (bool, bool, bool) { return a.tick(true) }
	a := &app{st: st, opened: true, last: old}
	if end, clean, _ := run(a); !end || !clean {
		t.Error("without favorites the program ends with its window")
	}
	st.Prefs.Favorites = []string{"x"}
	a = &app{st: st, opened: true, last: old}
	if end, clean, tell := run(a); end || !clean || !tell {
		t.Error("with favorites it stays and says so")
	}
	a.last = time.Now().Add(-time.Hour)
	if end, _, _ := run(a); end {
		t.Error("it must keep waiting")
	}
	a.opened, a.last = true, old
	if _, _, tell := run(a); tell {
		t.Error("said twice")
	}
	a.opened, a.conns = true, 1
	if end, clean, _ := run(a); end || clean {
		t.Error("the window is open")
	}
	a.stop = true
	if end, _, _ := run(a); !end {
		t.Error("quit")
	}
	st.Prefs.Leave = true
	if end, _, _ := run(&app{st: st, opened: true, last: old}); !end {
		t.Error("switched off, so it ends")
	}
}

func TestDrawing(t *testing.T) {
	var many []favorite
	for range 60 {
		many = append(many, favorite{"A mod with quite a long name", "An action with an even longer description", []Combo{{7, 34}, {0, 65}}, false}, favorite{"Ünïcode мод", "", nil, true})
	}
	for _, s := range [][2]int{{1280, 720}, {1920, 1080}, {2560, 1600}, {3840, 2160}, {3440, 1440}, {800, 1280}} {
		for _, small := range []bool{false, true} {
			for _, n := range []int{0, 1, 9, 25, 120} {
				m, x, y := drawOverlay(many[:n], Combo{7, 34}, small, s[0], s[1])
				if x < 0 || y < 0 || x+m.Rect.Dx() > s[0] || y+m.Rect.Dy() > s[1] {
					t.Errorf("%v small=%v n=%d: %v at %d,%d doesn't fit", s, small, n, m.Rect, x, y)
				}
				for i := 0; i < len(m.Pix); i += 4 { // Windows needs colors that aren't brighter than their opacity
					if q := m.Pix[i : i+4]; q[0] > q[3] || q[1] > q[3] || q[2] > q[3] {
						t.Fatalf("pixel %d: %v", i/4, q)
					}
				}
			}
		}
	}
}
