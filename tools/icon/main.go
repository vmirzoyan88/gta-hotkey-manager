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
	{40, 40, 984, 984, 210, color.NRGBA{11, 13, 11, 255}},
	{120, 110, 904, 850, 150, color.NRGBA{28, 120, 20, 255}},
	{120, 90, 904, 790, 150, color.NRGBA{75, 224, 58, 255}},
	{320, 240, 410, 640, 20, color.NRGBA{6, 18, 4, 255}},
	{624, 240, 714, 640, 20, color.NRGBA{6, 18, 4, 255}},
	{330, 395, 700, 485, 10, color.NRGBA{6, 18, 4, 255}},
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
