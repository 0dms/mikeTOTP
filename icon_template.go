package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// inLock reports whether a point of the 64x64 lock drawing is filled.
func inLock(x, y float64) bool {
	// Keyhole: a circle above a slot.
	if math.Hypot(x-32, y-41) < 4.5 || (math.Abs(x-32) < 2.5 && y >= 41 && y < 52) {
		return false
	}
	// Body: a rectangle with rounded corners.
	const r = 6
	dx := math.Max(math.Abs(x-32)-(23-r), 0)
	dy := math.Max(math.Abs(y-45)-(17-r), 0)
	if math.Hypot(dx, dy) <= r {
		return true
	}
	// Shackle: a half ring with straight legs.
	d := math.Abs(x - 32)
	if y < 18 {
		d = math.Hypot(x-32, y-18)
	}
	return y < 30 && d >= 9.5 && d <= 16
}

// templateIcon is the lock in black on transparent. macOS uses only its shape
// and draws it white or black to suit the menu bar.
func templateIcon() []byte {
	const size, sub = 64, 4
	im := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			n := 0
			for i := range sub * sub {
				if inLock(float64(x)+(float64(i%sub)+0.5)/sub, float64(y)+(float64(i/sub)+0.5)/sub) {
					n++
				}
			}
			im.SetNRGBA(x, y, color.NRGBA{A: uint8(n * 255 / (sub * sub))})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, im)
	return buf.Bytes()
}
