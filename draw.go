package main

import (
	_ "embed"
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

// The overlay is drawn here, without Windows' help, so it looks the same everywhere and can be tested anywhere.

//go:embed fonts/overlay.bin
var fontData []byte

type pt struct{ x, y float32 }
type glyph struct {
	adv float32
	ops []byte
	n   int
}
type face struct {
	upm, cap float32
	g        map[rune]glyph
}

const ( // the faces in overlay.bin
	fTitle = iota
	fText
	fBold
	fHeavy
)

var faces = loadFaces()

func loadFaces() []face {
	var out []face
	le := binary.LittleEndian
	for d := fontData; len(d) > 0; {
		n := int(le.Uint32(d))
		b := d[4 : 4+n]
		d = d[4+n:]
		f := face{upm: float32(le.Uint16(b)), cap: float32(int16(le.Uint16(b[4:]))), g: map[rune]glyph{}}
		cnt := int(le.Uint16(b[6:]))
		b = b[8:]
		for range cnt {
			r, adv, ops := rune(le.Uint16(b)), le.Uint16(b[2:]), int(le.Uint16(b[4:]))
			b = b[6:]
			k := 0
			for range ops {
				if b[k] == 2 {
					k += 9
				} else {
					k += 5
				}
			}
			f.g[r] = glyph{float32(adv), b[:k], ops}
			b = b[k:]
		}
		out = append(out, f)
	}
	return out
}

func (f *face) glyph(r rune) glyph {
	if g, ok := f.g[r]; ok {
		return g
	}
	return f.g['?']
}

func textWidth(f int, size float32, s string) float32 {
	var w float32
	for _, r := range s {
		w += faces[f].glyph(r).adv
	}
	return w * size / faces[f].upm
}

// path collects closed shapes as short straight lines.
type path struct {
	sub [][]pt
}

func (p *path) move(a pt) { p.sub = append(p.sub, []pt{a}) }
func (p *path) line(a pt) { i := len(p.sub) - 1; p.sub[i] = append(p.sub[i], a) }
func (p *path) quad(c, a pt) {
	s := p.sub[len(p.sub)-1]
	o := s[len(s)-1]
	for i := 1; i <= 8; i++ {
		t := float32(i) / 8
		u := 1 - t
		p.line(pt{u*u*o.x + 2*u*t*c.x + t*t*a.x, u*u*o.y + 2*u*t*c.y + t*t*a.y})
	}
}

func roundRect(x, y, w, h, r float32) *path {
	p := &path{}
	p.move(pt{x + r, y})
	arc := func(cx, cy, from float64) {
		for i := 0; i <= 12; i++ {
			a := (from + float64(i)/12*90) * math.Pi / 180
			p.line(pt{float32(cx + float64(r)*math.Cos(a)), float32(cy + float64(r)*math.Sin(a))})
		}
	}
	arc(float64(x+w-r), float64(y+r), -90)
	arc(float64(x+w-r), float64(y+h-r), 0)
	arc(float64(x+r), float64(y+h-r), 90)
	arc(float64(x+r), float64(y+r), 180)
	return p
}

func star(x, y, size float32) *path {
	p := &path{}
	for i, a := range []pt{{12, 1.8}, {15.1, 8.4}, {22.3, 9.3}, {17, 14.3}, {18.4, 21.4}, {12, 17.9}, {5.6, 21.4}, {7, 14.3}, {1.7, 9.3}, {8.9, 8.4}} {
		a = pt{x + a.x*size/24, y + a.y*size/24}
		if i == 0 {
			p.move(a)
		} else {
			p.line(a)
		}
	}
	return p
}

// fill paints a path with smooth edges. The image holds colors already multiplied by their opacity, as Windows wants them.
func fill(m *image.RGBA, p *path, c color.NRGBA) {
	x0, y0, x1, y1 := float32(1e9), float32(1e9), float32(-1e9), float32(-1e9)
	for _, s := range p.sub {
		for _, a := range s {
			x0, y0, x1, y1 = min(x0, a.x), min(y0, a.y), max(x1, a.x), max(y1, a.y)
		}
	}
	ox, oy := int(math.Floor(float64(x0))), int(math.Floor(float64(y0)))
	w, h := int(math.Ceil(float64(x1)))-ox+1, int(math.Ceil(float64(y1)))-oy+1
	if w <= 1 || h <= 1 || w > 9000 || h > 9000 {
		return
	}
	acc := make([]float32, w*h+w+2) // how much each edge adds to the pixels on its right
	edge := func(a, b pt) {
		if a.y == b.y {
			return
		}
		dir := float32(1)
		if a.y > b.y {
			a, b, dir = b, a, -1
		}
		dx := (b.x - a.x) / (b.y - a.y)
		x := a.x
		for y := int(a.y); y < h && float32(y) < b.y; y++ {
			dy := min(float32(y+1), b.y) - max(float32(y), a.y)
			if dy <= 0 {
				continue
			}
			xn := x + dx*dy
			d := dy * dir
			l, r := x, xn
			if l > r {
				l, r = r, l
			}
			li, row := int(l), y*w
			if r <= float32(li+1) {
				mid := (l+r)/2 - float32(li)
				acc[row+li] += d * (1 - mid)
				acc[row+li+1] += d * mid
			} else {
				s := 1 / (r - l)
				f := l - float32(li)
				a0 := s * (1 - f) * (1 - f) / 2
				ri := int(math.Ceil(float64(r)))
				g := r - float32(ri) + 1
				am := s * g * g / 2
				acc[row+li] += d * a0
				if ri == li+2 {
					acc[row+li+1] += d * (1 - a0 - am)
				} else {
					a1 := s * (1.5 - f)
					acc[row+li+1] += d * (a1 - a0)
					for i := li + 2; i < ri-1; i++ {
						acc[row+i] += d * s
					}
					a2 := a1 + float32(ri-li-3)*s
					acc[row+ri-1] += d * (1 - a2 - am)
				}
				acc[row+ri] += d * am
			}
			x = xn
		}
	}
	for _, s := range p.sub {
		for i, a := range s {
			b := s[(i+1)%len(s)]
			edge(pt{a.x - float32(ox), a.y - float32(oy)}, pt{b.x - float32(ox), b.y - float32(oy)})
		}
	}
	b := m.Bounds()
	al := float32(c.A) / 255
	for y := range h {
		var sum float32
		for x := range w {
			sum += acc[y*w+x]
			v := min(float32(math.Abs(float64(sum))), 1) * al
			if v < .002 || x+ox < 0 || y+oy < 0 || x+ox >= b.Dx() || y+oy >= b.Dy() {
				continue
			}
			q := m.Pix[(y+oy)*m.Stride+(x+ox)*4:]
			q[3] = uint8(float32(q[3])*(1-v) + 255*v + .5)
			q[0] = min(q[3], uint8(float32(q[0])*(1-v)+float32(c.R)*v+.5))
			q[1] = min(q[3], uint8(float32(q[1])*(1-v)+float32(c.G)*v+.5))
			q[2] = min(q[3], uint8(float32(q[2])*(1-v)+float32(c.B)*v+.5))
		}
	}
}

// text writes s with its left edge at x and its capitals centered on y, and gives back where it ended.
func text(m *image.RGBA, f int, size, x, y float32, s string, c color.NRGBA) float32 {
	fc := &faces[f]
	k := size / fc.upm
	base := y + fc.cap*k/2
	at := func(b []byte) pt {
		le := binary.LittleEndian
		return pt{x + float32(int16(le.Uint16(b)))*k, base - float32(int16(le.Uint16(b[2:])))*k}
	}
	for _, r := range s {
		g := fc.glyph(r)
		p := &path{}
		b := g.ops
		for range g.n {
			switch b[0] {
			case 0:
				p.move(at(b[1:]))
				b = b[5:]
			case 1:
				p.line(at(b[1:]))
				b = b[5:]
			default:
				p.quad(at(b[1:]), at(b[5:]))
				b = b[9:]
			}
		}
		if len(p.sub) > 0 {
			fill(m, p, c)
		}
		x += g.adv * k
	}
	return x
}
