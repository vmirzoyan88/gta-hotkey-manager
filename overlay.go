package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"
)

// Prefs are the settings of the Most Wanted list.
type Prefs struct {
	Favorites []string `json:"favorites"`
	Hotkey    Combo    `json:"hotkey"`
	Small     bool     `json:"small"` // the small list instead of the panel
	Leave     bool     `json:"leave"` // end the program with its window instead of staying ready
}

var defaultHotkey = Combo{modCtrl | modShift, '7'}

func (p *Prefs) fix() {
	if hotkeyProblem(p.Hotkey) != "" {
		p.Hotkey = defaultHotkey
	}
	if p.Favorites == nil {
		p.Favorites = []string{}
	}
}

// hotkeyProblem says why a key can't open the overlay, or "". Windows takes the key away from every other program, so plain typing keys are out.
func hotkeyProblem(c Combo) string {
	n, ok := display[c.VK]
	switch {
	case !ok || c.VK >= 256 || c.VK < 8 || c.Mods < 0 || c.Mods > 7:
		return "that key can't be used here"
	case c.VK >= 16 && c.VK <= 18 || c.VK >= 160 && c.VK <= 165:
		return "add another key to " + n
	case c.VK == 27:
		return "Esc can't be used here"
	case c.VK == 123 && c.Mods == 0:
		return "Windows keeps F12 for itself. Add Ctrl, Alt or Shift"
	case c.Mods&(modCtrl|modAlt) == 0 && !(c.VK >= 112 && c.VK <= 135):
		return "add Ctrl or Alt, or use an F key. The game wouldn't get " + comboName(c) + " any more"
	case c.Mods == modAlt && (c.VK == 9 || c.VK == 115), c.Mods == modCtrl|modAlt && c.VK == 46:
		return "Windows uses " + comboName(c) + " itself"
	}
	return ""
}

type favorite struct {
	mod, action string
	combos      []Combo
	off         bool
}

func favorites(list []*Binding, ids []string) []favorite {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []favorite
	for _, b := range list {
		if want[b.ID] {
			out = append(out, favorite{b.Mod, b.Action, b.Combos, b.Off != ""})
		}
	}
	return out
}

func caps(c Combo) []string { return strings.Split(comboName(c), " + ") }

func rgb(h uint32, a float32) color.NRGBA {
	return color.NRGBA{uint8(h >> 16), uint8(h >> 8), uint8(h), uint8(a*255 + .5)}
}

const (
	cBack   = 0x0c0b0a
	cText   = 0xf5f2ee
	cDim    = 0xc3bab1
	cLine   = 0x2a2522
	cOrange = 0xf97316
	cLight  = 0xfa944d
	cInk    = 0x140900
)

// drawOverlay makes the picture for a screen of sw by sh pixels and says where its top left corner goes.
func drawOverlay(favs []favorite, key Combo, small bool, sw, sh int) (*image.RGBA, int, int) {
	s := min(float32(sw)/1600, float32(sh)/900)
	if small {
		return drawSmall(favs, s, sw, sh)
	}
	return drawPanel(favs, key, s, sw, sh)
}

const nothing = "No favorites yet. Click the star next to a hotkey to add it."

// fit shrinks long lists down to .6 and then cuts them. It gives the scale and how many rows are shown.
func fit(n int, s, room, row float32) (float32, int) {
	if need := float32(n) * row * s; need > room {
		k := max(room/need, .6)
		s *= k
		if show := int(room / (row * s)); show < n {
			return s, max(show-1, 1) // the last line says how many are missing
		}
	}
	return s, n
}

func shorten(f int, size float32, t string, w float32) string {
	if textWidth(f, size, t) <= w {
		return t
	}
	r := []rune(t)
	for len(r) > 1 && textWidth(f, size, string(r)+"…") > w {
		r = r[:len(r)-1]
	}
	return strings.TrimSpace(string(r)) + "…"
}

func drawPanel(favs []favorite, key Combo, s float32, sw, sh int) (*image.RGBA, int, int) {
	const row, head, foot, pad, edge = 54, 77, 62, 28, 48
	full := s
	s, show := fit(len(favs), s, float32(sh)-(head+foot+2*edge)*s, row)
	capW := func(c string) float32 { return max(textWidth(fHeavy, 18*s, c), 28*s) + 22*s }
	keysW := func(f favorite) float32 {
		if len(f.combos) == 0 {
			return textWidth(fText, 18*s, "None")
		}
		var w float32
		for i, c := range f.combos {
			if i > 0 {
				w += textWidth(fText, 16*s, "or") + 14*s
			}
			for j, k := range caps(c) {
				if j > 0 {
					w += 6 * s
				}
				w += capW(k)
			}
		}
		return w
	}
	w := 640 * s
	if len(favs) == 0 {
		w = max(w, textWidth(fText, 20*s, nothing)+2*pad*s)
	}
	for _, f := range favs[:show] {
		w = max(w, textWidth(fText, 20*s, f.mod)+33*s+textWidth(fBold, 20*s, f.action)+24*s+keysW(f)+2*pad*s)
	}
	w = min(w, float32(sw)-2*edge*full)
	lines := show
	if show < len(favs) || len(favs) == 0 {
		lines++
	}
	h := (head + foot + float32(lines)*row) * s
	m := image.NewRGBA(image.Rect(0, 0, int(w+1), int(h+1)))
	fill(m, roundRect(0, 0, w, h, 14*s), rgb(0x3c3937, .95))
	b := max(1, s)
	clearInside(m, roundRect(b, b, w-2*b, h-2*b, 14*s-b), rgb(cBack, .88))
	l, r := pad*s, w-pad*s
	text(m, fTitle, 34*s, l, 37*s, "MOST WANTED", rgb(cText, 1))
	for i := range 5 {
		fill(m, star(r-float32(5-i)*29*s+5*s, 25*s, 24*s), rgb(cOrange, 1))
	}
	fill(m, roundRect(0, 68*s, w, 3*s, 0), rgb(cOrange, 1))
	y := head * s
	for _, f := range favs[:show] {
		c := y + row*s/2
		a := float32(1)
		if f.off {
			a = .5
		}
		kx := r - keysW(f)
		x := text(m, fText, 20*s, l, c, shorten(fText, 20*s, f.mod, (kx-l)*.55), rgb(cDim, a))
		chevron(m, x+12*s, c, s, a)
		x += 33 * s
		text(m, fBold, 20*s, x, c, shorten(fBold, 20*s, f.action, kx-20*s-x), rgb(cText, a))
		if len(f.combos) == 0 {
			text(m, fText, 18*s, kx, c, "None", rgb(cDim, a))
		}
		for i, co := range f.combos {
			if i > 0 {
				kx = text(m, fText, 16*s, kx+7*s, c, "or", rgb(cDim, a)) + 7*s
			}
			for j, k := range caps(co) {
				if j > 0 {
					kx += 6 * s
				}
				cw := capW(k)
				fill(m, roundRect(kx, c-17*s, cw, 34*s, 7*s), rgb(cOrange, a))
				text(m, fHeavy, 18*s, kx+(cw-textWidth(fHeavy, 18*s, k))/2, c, k, rgb(cInk, 1))
				kx += cw
			}
		}
		y += row * s
		fill(m, roundRect(l, y-max(1, s), r-l, max(1, s), 0), rgb(cLine, 1))
	}
	if len(favs) == 0 {
		text(m, fText, 20*s, l, y+row*s/2, nothing, rgb(cText, 1))
		y += row * s
	} else if show < len(favs) {
		text(m, fText, 18*s, l, y+row*s/2, fmt.Sprintf("and %d more", len(favs)-show), rgb(cDim, 1))
		y += row * s
	}
	text(m, fText, 16*s, l, y+foot*s/2, "Press "+comboName(key)+" again to close", rgb(cDim, 1))
	return m, sw - int(edge*full) - m.Rect.Dx(), int(edge * full)
}

func drawSmall(favs []favorite, s float32, sw, sh int) (*image.RGBA, int, int) {
	const row, head, pad, edge = 29, 46, 18, 24
	full := s
	s, show := fit(len(favs), s, float32(sh)-(head+10+2*edge)*s, row)
	keys := func(f favorite) string { return combosName(f.combos) }
	w := textWidth(fTitle, 18*s, "MOST WANTED") + 26*s
	if len(favs) == 0 {
		w = max(w, textWidth(fText, 16*s, nothing))
	}
	for _, f := range favs[:show] {
		w = max(w, textWidth(fText, 16*s, f.mod)+24*s+textWidth(fBold, 16*s, f.action)+28*s+textWidth(fHeavy, 16*s, keys(f)))
	}
	w = min(w+2*pad*s, float32(sw)-2*edge*full)
	lines := show
	if show < len(favs) || len(favs) == 0 {
		lines++
	}
	h := (head + 8 + float32(lines)*row) * s
	m := image.NewRGBA(image.Rect(0, 0, int(w+1), int(h+1)))
	fill(m, roundRect(0, 0, w, h, 10*s), rgb(cBack, .82))
	l, r := pad*s, w-pad*s
	fill(m, star(l, 14*s, 18*s), rgb(cOrange, 1))
	text(m, fTitle, 18*s, l+26*s, 24*s, "MOST WANTED", rgb(cText, 1))
	y := head * s
	for _, f := range favs[:show] {
		c := y + row*s/2
		a := float32(1)
		if f.off {
			a = .5
		}
		kx := r - textWidth(fHeavy, 16*s, keys(f))
		x := text(m, fText, 16*s, l, c, shorten(fText, 16*s, f.mod, (kx-l)*.55), rgb(cDim, a))
		x = text(m, fHeavy, 16*s, x+7*s, c, ">", rgb(cOrange, a)) + 7*s
		text(m, fBold, 16*s, x, c, shorten(fBold, 16*s, f.action, kx-14*s-x), rgb(cText, a))
		text(m, fHeavy, 16*s, kx, c, keys(f), rgb(cLight, a))
		y += row * s
	}
	if len(favs) == 0 {
		text(m, fText, 16*s, l, y+row*s/2, nothing, rgb(cText, 1))
	} else if show < len(favs) {
		text(m, fText, 16*s, l, y+row*s/2, fmt.Sprintf("and %d more", len(favs)-show), rgb(cDim, 1))
	}
	return m, int(edge * full), int(edge * full)
}

// clearInside replaces what is under a shape instead of painting over it, so the game shows through.
func clearInside(m *image.RGBA, p *path, c color.NRGBA) {
	hole := image.NewRGBA(m.Rect)
	fill(hole, p, color.NRGBA{A: 255})
	a := float32(c.A) / 255
	for i := 0; i < len(m.Pix); i += 4 {
		v := float32(hole.Pix[i+3]) / 255
		for k, n := range [4]float32{float32(c.R) * a, float32(c.G) * a, float32(c.B) * a, 255 * a} {
			m.Pix[i+k] = uint8(float32(m.Pix[i+k])*(1-v) + n*v + .5)
		}
		for k := range 3 {
			m.Pix[i+k] = min(m.Pix[i+k], m.Pix[i+3])
		}
	}
}

func chevron(m *image.RGBA, x, y, s, a float32) {
	p := &path{}
	for i, q := range []pt{{0, -5.5}, {1.7, -7.2}, {8.9, 0}, {1.7, 7.2}, {0, 5.5}, {5.5, 0}} {
		q = pt{x + q.x*s, y + q.y*s}
		if i == 0 {
			p.move(q)
		} else {
			p.line(q)
		}
	}
	fill(m, p, rgb(cOrange, a))
}
