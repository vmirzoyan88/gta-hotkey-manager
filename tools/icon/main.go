// Command icon draws the program's icon and writes icon.ico.
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
)

type rect struct {
	x0, y0, x1, y1, r float64
	c                 color.NRGBA
}

var shapes = []rect{
	{40, 40, 984, 984, 210, color.NRGBA{12, 11, 10, 255}},
	{110, 110, 914, 870, 160, color.NRGBA{168, 70, 8, 255}},
	{110, 90, 914, 810, 160, color.NRGBA{249, 115, 22, 255}},
}

var (
	ink  = color.NRGBA{20, 9, 0, 255}
	star = [][2]float64{{12, 1.8}, {15.1, 8.4}, {22.3, 9.3}, {17, 14.3}, {18.4, 21.4}, {12, 17.9}, {5.6, 21.4}, {7, 14.3}, {1.7, 9.3}, {8.9, 8.4}}
)

func inStar(x, y float64) bool {
	x, y = (x-512)/23+12, (y-448)/23+12
	in := false
	for i, a := range star {
		b := star[(i+1)%len(star)]
		if (a[1] > y) != (b[1] > y) && x < (b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

func (s rect) has(x, y float64) bool {
	if x < s.x0 || x > s.x1 || y < s.y0 || y > s.y1 {
		return false
	}
	dx := max(s.x0+s.r-x, x-(s.x1-s.r), 0)
	dy := max(s.y0+s.r-y, y-(s.y1-s.r), 0)
	return dx*dx+dy*dy <= s.r*s.r
}

func draw(size int) []byte {
	const n = 8 // samples per pixel, each way
	m := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := range size {
		for px := range size {
			var r, g, b, a int
			for i := range n * n {
				x := (float64(px) + (float64(i%n)+.5)/n) * 1024 / float64(size)
				y := (float64(py) + (float64(i/n)+.5)/n) * 1024 / float64(size)
				if inStar(x, y) {
					r, g, b, a = r+int(ink.R), g+int(ink.G), b+int(ink.B), a+1
					continue
				}
				for k := len(shapes) - 1; k >= 0; k-- {
					if s := shapes[k]; s.has(x, y) {
						r, g, b, a = r+int(s.c.R), g+int(s.c.G), b+int(s.c.B), a+1
						break
					}
				}
			}
			if a > 0 {
				m.SetNRGBA(px, py, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a * 255 / (n * n))})
			}
		}
	}
	var o bytes.Buffer
	if err := png.Encode(&o, m); err != nil {
		log.Fatal(err)
	}
	return o.Bytes()
}

func main() {
	sizes := []int{16, 24, 32, 48, 64, 256}
	var head, body bytes.Buffer
	le := func(v any) { binary.Write(&head, binary.LittleEndian, v) }
	le([]uint16{0, 1, uint16(len(sizes))})
	for _, s := range sizes {
		p := draw(s)
		le([]uint8{uint8(s), uint8(s), 0, 0}) // 256 is written as 0
		le([]uint16{1, 32})
		le([]uint32{uint32(len(p)), uint32(6 + 16*len(sizes) + body.Len())})
		body.Write(p)
	}
	if err := os.WriteFile("icon.ico", append(head.Bytes(), body.Bytes()...), 0o644); err != nil {
		log.Fatal(err)
	}
}
