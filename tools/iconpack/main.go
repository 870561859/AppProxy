// iconpack converts the design PNG into a multi-resolution Windows ICO file
// and renders simple, matching notification-area state indicators.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	input := flag.String("input", "", "optional main logo PNG")
	out := flag.String("out", "internal/ui/assets", "icon output directory")
	flag.Parse()
	if err := run(*input, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(input, out string) error {
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	var logo image.Image = mark(color.NRGBA{R: 39, G: 93, B: 183, A: 255})
	if input != "" {
		f, err := os.Open(input)
		if err != nil {
			return err
		}
		defer f.Close()
		logo, err = png.Decode(f)
		if err != nil {
			return err
		}
	}
	if err := writeICO(filepath.Join(out, "app.ico"), logo, []int{16, 24, 32, 48, 64, 128, 256}); err != nil {
		return err
	}
	states := map[string]color.NRGBA{
		"tray-idle.ico":   {R: 100, G: 116, B: 139, A: 255},
		"tray-active.ico": {R: 20, G: 153, B: 92, A: 255},
		"tray-busy.ico":   {R: 217, G: 142, B: 29, A: 255},
		"tray-error.ico":  {R: 208, G: 68, B: 77, A: 255},
	}
	for name, c := range states {
		if err := writeICO(filepath.Join(out, name), mark(c), []int{16, 20, 24, 32, 48, 64}); err != nil {
			return err
		}
	}
	return nil
}

func mark(base color.NRGBA) *image.NRGBA {
	const n = 256
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx, fy := float64(x)+.5, float64(y)+.5
			dx, dy := math.Max(52-fx, fx-204), math.Max(52-fy, fy-204)
			if math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) > 42 {
				continue
			}
			img.SetNRGBA(x, y, base)
			// Branching route: one source connects to two destinations.
			if segmentDistance(fx, fy, 64, 128, 178, 72) < 13 || segmentDistance(fx, fy, 64, 128, 178, 184) < 13 || math.Hypot(fx-64, fy-128) < 23 || math.Hypot(fx-178, fy-72) < 20 || math.Hypot(fx-178, fy-184) < 20 {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	return img
}

func segmentDistance(x, y, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := math.Max(0, math.Min(1, ((x-ax)*dx+(y-ay)*dy)/(dx*dx+dy*dy)))
	return math.Hypot(x-(ax+t*dx), y-(ay+t*dy))
}

// area averages colors in premultiplied-alpha space for crisp small icons.
func resize(src image.Image, size int) *image.NRGBA {
	bounds := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			x0, x1 := x*bounds.Dx()/size, (x+1)*bounds.Dx()/size
			y0, y1 := y*bounds.Dy()/size, (y+1)*bounds.Dy()/size
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if y1 <= y0 {
				y1 = y0 + 1
			}
			var r, g, b, a, count uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					rr, gg, bb, aa := src.At(bounds.Min.X+sx, bounds.Min.Y+sy).RGBA()
					r += uint64(rr)
					g += uint64(gg)
					b += uint64(bb)
					a += uint64(aa)
					count++
				}
			}
			if a != 0 {
				dst.SetNRGBA(x, y, color.NRGBA{R: uint8(r * 255 / a), G: uint8(g * 255 / a), B: uint8(b * 255 / a), A: uint8(a / count / 257)})
			}
		}
	}
	return dst
}

func writeICO(path string, src image.Image, sizes []int) error {
	var data bytes.Buffer
	header := make([]byte, 6+16*len(sizes))
	binary.LittleEndian.PutUint16(header[2:4], 1)
	binary.LittleEndian.PutUint16(header[4:6], uint16(len(sizes)))
	for i, size := range sizes {
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, resize(src, size)); err != nil {
			return err
		}
		entry := header[6+i*16 : 6+(i+1)*16]
		entry[0], entry[1] = byte(size), byte(size)
		binary.LittleEndian.PutUint16(entry[4:6], 1)
		binary.LittleEndian.PutUint16(entry[6:8], 32)
		binary.LittleEndian.PutUint32(entry[8:12], uint32(encoded.Len()))
		binary.LittleEndian.PutUint32(entry[12:16], uint32(len(header)+data.Len()))
		data.Write(encoded.Bytes())
	}
	return os.WriteFile(path, append(header, data.Bytes()...), 0644)
}
