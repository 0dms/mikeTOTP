package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/multi/qrcode"
)

var (
	errNoQR         = errors.New("No QR code was found. Show the whole code on the screen, then scan again. You can also open a saved image of it.")
	errOtherQR      = errors.New("The QR code found is not for a standard authenticator app. If the website suggests its own app, choose to use another one. You can also open a saved image of the code.")
	errSeveralQR    = errors.New("Several account QR codes were found. Show only one on the screen, then scan again. You can also open a saved image of it.")
	errScreenAccess = errors.New("mikeTOTP is not allowed to see the screen. Allow it, then scan again. You can also open a saved image of the code.")
	errBadImage     = errors.New("This image cannot be read. Choose a PNG, JPEG or GIF file.")
)

// maxPixels limits memory for images; larger ones are refused.
const maxPixels = 100 << 20

// toGray flattens an image onto white.
func toGray(im image.Image) *image.Gray {
	if g, ok := im.(*image.Gray); ok && g.Stride == g.Rect.Dx() && g.Rect.Min == (image.Point{}) {
		return g
	}
	r := image.Rect(0, 0, im.Bounds().Dx(), im.Bounds().Dy())
	flat := image.NewRGBA(r)
	draw.Draw(flat, r, image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(flat, r, im, im.Bounds().Min, draw.Over)
	return grayFrom(flat.Pix, r.Dx(), r.Dy(), 0, 2)
}

// grayFrom converts packed 32-bit pixels with red and blue at these offsets.
func grayFrom(pix []byte, w, h, red, blue int) *image.Gray {
	g := image.NewGray(image.Rect(0, 0, w, h))
	for i := range g.Pix {
		p := pix[4*i : 4*i+4]
		g.Pix[i] = uint8((int(p[red])*299 + int(p[1])*587 + int(p[blue])*114) / 1000)
	}
	return g
}

// shrink averages blocks of n×n pixels.
func shrink(g *image.Gray, n int) *image.Gray {
	out := image.NewGray(image.Rect(0, 0, g.Rect.Dx()/n, g.Rect.Dy()/n))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			sum := 0
			for j := range n {
				row := (y*n+j)*g.Stride + x*n
				for _, v := range g.Pix[row : row+n] {
					sum += int(v)
				}
			}
			out.Pix[y*out.Stride+x] = uint8(sum / (n * n))
		}
	}
	return out
}

// readQR returns the texts of the QR codes in the image.
func readQR(g *image.Gray) (texts []string) {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	if w < 21 || h < 21 {
		return nil
	}
	defer func() {
		if r := recover(); r != nil { // the image is untrusted input
			fmt.Fprintln(os.Stderr, "QR code reader failed:", r)
		}
	}()
	// Dark codes on light first, then the reverse, which dark pages use.
	light := gozxing.NewLuminanceSourceFromImage(g)
	for _, source := range []gozxing.LuminanceSource{light, light.Invert()} {
		bitmap, e := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(source))
		if e != nil {
			return texts
		}
		found, _ := qrcode.NewQRCodeMultiReader().DecodeMultiple(bitmap, nil)
		for _, r := range found {
			if !slices.Contains(texts, r.GetText()) {
				texts = append(texts, r.GetText())
			}
		}
		if len(texts) > 0 {
			break
		}
	}
	return texts
}

// findAccountLink returns the only otpauth link shown as a QR code.
func findAccountLink(images []*image.Gray) (string, error) {
	other := false
	// High-resolution screens are read better, and faster, at a lower one.
	for _, n := range []int{2, 1, 4} {
		var links []string
		for _, g := range images {
			if n > 1 {
				g = shrink(g, n)
			}
			for _, text := range readQR(g) {
				if !strings.HasPrefix(strings.ToLower(text), "otpauth://") {
					other = true
					continue
				}
				_, secret, e := parseInput(text, Account{Algorithm: "SHA1", Digits: 6, Period: 30})
				clear(secret)
				if e != nil {
					other = true
				} else if !slices.Contains(links, text) {
					links = append(links, text)
				}
			}
		}
		switch len(links) {
		case 0:
		case 1:
			return links[0], nil
		default:
			return "", errSeveralQR
		}
	}
	if other {
		return "", errOtherQR
	}
	return "", errNoQR
}

// readImage loads an image file.
func readImage(path string) (*image.Gray, error) {
	info, e := os.Stat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > maxPixels {
		return nil, errBadImage
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return nil, errBadImage
	}
	size, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || size.Width <= 0 || size.Height <= 0 || size.Width > maxPixels/size.Height {
		return nil, errBadImage
	}
	im, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return nil, errBadImage
	}
	return toGray(im), nil
}

// linkLabel returns the issuer and account that an otpauth link names.
func linkLabel(link string) (issuer, account string) {
	u, e := url.Parse(strings.TrimSpace(link))
	if e != nil {
		return "", ""
	}
	account = strings.TrimPrefix(u.Path, "/")
	if before, after, ok := strings.Cut(account, ":"); ok {
		issuer, account = before, after
	}
	if i := u.Query().Get("issuer"); i != "" {
		issuer = i
	}
	plain := func(s string) string {
		s = strings.Map(func(r rune) rune {
			if !unicode.IsPrint(r) {
				return -1
			}
			return r
		}, strings.TrimSpace(s))
		if r := []rune(s); len(r) > 60 {
			s = string(r[:60]) + "…"
		}
		return s
	}
	return plain(issuer), plain(account)
}

var withoutAccents = strings.NewReplacer("à", "a", "â", "a", "ä", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "É", "E", "È", "E", "À", "A", "Ç", "C", " ", "-")

// suggestName makes an account name from a link that no account uses yet.
func suggestName(link string, accounts []Account) string {
	issuer, account := linkLabel(link)
	if issuer == "" {
		issuer, _, _ = strings.Cut(account, "@")
	}
	name := strings.Map(func(r rune) rune {
		if r < 128 && (r == '.' || r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return -1
	}, withoutAccents.Replace(issuer))
	name = strings.Trim(name[:min(len(name), 30)], "._-")
	if !nameRE.MatchString(name) {
		return ""
	}
	taken := func(n string) bool {
		return slices.ContainsFunc(accounts, func(a Account) bool { return strings.EqualFold(a.Name, n) })
	}
	unique := name
	for i := 2; taken(unique); i++ {
		unique = fmt.Sprintf("%s-%d", name, i)
	}
	return unique
}
