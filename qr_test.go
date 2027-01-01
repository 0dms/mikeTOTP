package main

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/makiuchi-d/gozxing"
	zxqr "github.com/makiuchi-d/gozxing/qrcode"
)

const testLink = "otpauth://totp/Example%20Inc:alice@example.com?secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP&issuer=Example%20Inc"

// fakeScreen looks somewhat like a desktop with windows and text.
func fakeScreen(w, h int) *image.RGBA {
	r := rand.New(rand.NewSource(1))
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(im, im.Rect, image.NewUniform(color.RGBA{40, 70, 110, 255}), image.Point{}, draw.Src)
	for range 6 {
		x, y := r.Intn(w/2), r.Intn(h/2)
		win := image.Rect(x, y, x+w/2, y+h/2)
		draw.Draw(im, win, image.NewUniform(color.Gray{uint8(200 + r.Intn(55))}), image.Point{}, draw.Src)
		for ty := win.Min.Y + 20; ty < win.Max.Y-20; ty += 24 {
			for tx := win.Min.X + 20; tx < win.Max.X-40; tx += 4 + r.Intn(9) {
				draw.Draw(im, image.Rect(tx, ty, tx+1+r.Intn(4), ty+3+r.Intn(12)), image.NewUniform(color.Gray{uint8(r.Intn(90))}), image.Point{}, draw.Src)
			}
		}
	}
	return im
}

// drawQR draws a code with its margin, and module pixels per square.
func drawQR(t *testing.T, im draw.Image, at image.Point, text string, module int, dark, light color.Color) {
	t.Helper()
	m, e := zxqr.NewQRCodeWriter().Encode(text, gozxing.BarcodeFormat_QR_CODE, 0, 0, nil)
	if e != nil {
		t.Fatal(e)
	}
	for y := range m.GetHeight() {
		for x := range m.GetWidth() {
			c := light
			if m.Get(x, y) {
				c = dark
			}
			draw.Draw(im, image.Rect(x*module, y*module, (x+1)*module, (y+1)*module).Add(at), image.NewUniform(c), image.Point{}, draw.Src)
		}
	}
}

func TestFindAccountLink(t *testing.T) {
	const phone = "phonefactor://activate_account?code=123"
	for _, c := range []struct {
		name    string
		modules []int
		texts   []string
		reverse bool
		want    error
	}{
		{"none", nil, nil, false, errNoQR},
		{"small", []int{3}, []string{testLink}, false, nil},
		{"medium", []int{6}, []string{testLink}, false, nil},
		{"large", []int{14}, []string{testLink}, false, nil},
		{"dark page", []int{6}, []string{testLink}, true, nil},
		{"other code", []int{6}, []string{phone}, false, errOtherQR},
		{"with another code", []int{6, 6}, []string{testLink, phone}, false, nil},
		{"counter", []int{6}, []string{"otpauth://hotp/x?secret=JBSWY3DPEHPK3PXP&counter=1"}, false, errOtherQR},
		{"several", []int{6, 6}, []string{testLink, testLink + "&period=60"}, false, errSeveralQR},
		{"twice the same", []int{6, 6}, []string{testLink, testLink}, false, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			im := fakeScreen(2560, 1600)
			for i, text := range c.texts {
				dark, light := color.Color(color.Black), color.Color(color.White)
				if c.reverse {
					dark, light = light, color.Gray{20}
				}
				drawQR(t, im, image.Pt(300+1000*i, 400), text, c.modules[i], dark, light)
			}
			link, e := findAccountLink([]*image.Gray{toGray(im)})
			if !errors.Is(e, c.want) || (e == nil) != (link == testLink) {
				t.Errorf("%q %v, want %v", link, e, c.want)
			}
		})
	}
}

func TestReadImage(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 500, 500)) // transparent
	drawQR(t, im, image.Pt(20, 20), testLink, 6, color.Black, color.Transparent)
	path := filepath.Join(t.TempDir(), "code.png")
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = png.Encode(f, im); e != nil {
		t.Fatal(e)
	}
	f.Close()
	g, e := readImage(path)
	if e != nil {
		t.Fatal(e)
	}
	if link, e := findAccountLink([]*image.Gray{g}); link != testLink {
		t.Errorf("%q %v", link, e)
	}
	if e = os.WriteFile(path, []byte("no image"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{path, filepath.Dir(path), path + "x"} {
		if _, e = readImage(p); !errors.Is(e, errBadImage) {
			t.Errorf("%s: %v", p, e)
		}
	}
}

func TestSuggestName(t *testing.T) {
	taken := []Account{{Name: "github"}, {Name: "GitHub-2"}}
	for _, c := range [][2]string{
		{testLink, "Example-Inc"},
		{"otpauth://totp/GitHub:me?secret=x", "GitHub-3"},
		{"otpauth://totp/me@example.com?secret=x", "me"},
		{"otpauth://totp/x?secret=x&issuer=Universit%C3%A9%20de%20Montr%C3%A9al", "Universite-de-Montreal"},
		{"otpauth://totp/?secret=x", ""},
		{"otpauth://totp/%E2%98%83?secret=x", ""},
	} {
		if got := suggestName(c[0], taken); got != c[1] {
			t.Errorf("%s: %q, want %q", c[0], got, c[1])
		}
	}
}
