package main

import (
	"context"
	"fmt"
	"image"
	"net/url"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// captureScreens returns one picture of all screens.
func captureScreens(ctx context.Context) ([]*image.Gray, error) {
	capture := captureX11
	if isWayland() {
		capture = capturePortal
	}
	g, e := capture(ctx)
	if e != nil {
		fmt.Fprintln(os.Stderr, "Could not capture the screen:", e)
		return nil, errScreenAccess
	}
	return []*image.Gray{g}, nil
}

func captureX11(context.Context) (*image.Gray, error) {
	conn, e := xgb.NewConn()
	if e != nil {
		return nil, e
	}
	defer conn.Close()
	setup := xproto.Setup(conn)
	screen := setup.DefaultScreen(conn)
	w, h := int(screen.WidthInPixels), int(screen.HeightInPixels)
	packed := false
	for _, f := range setup.PixmapFormats {
		packed = packed || f.Depth == screen.RootDepth && f.BitsPerPixel == 32
	}
	if !packed || screen.RootDepth < 24 || w*h > maxPixels {
		return nil, fmt.Errorf("unsupported screen format: %d×%d, depth %d", w, h, screen.RootDepth)
	}
	red, blue := 2, 0
	if setup.ImageByteOrder == xproto.ImageOrderMSBFirst {
		return nil, fmt.Errorf("unsupported byte order")
	}
	g := image.NewGray(image.Rect(0, 0, w, h))
	const rows = 256 // keeps each answer small
	for y := 0; y < h; y += rows {
		n := min(rows, h-y)
		r, e := xproto.GetImage(conn, xproto.ImageFormatZPixmap, xproto.Drawable(screen.Root), 0, int16(y), uint16(w), uint16(n), 0xFFFFFFFF).Reply()
		if e != nil {
			return nil, e
		}
		if len(r.Data) < 4*w*n {
			return nil, fmt.Errorf("incomplete picture")
		}
		copy(g.Pix[y*w:], grayFrom(r.Data, w, n, red, blue).Pix)
		clear(r.Data)
	}
	return g, nil
}

// capturePortal asks the desktop, which may ask the user. It answers with a
// file, which is deleted right after reading.
func capturePortal(ctx context.Context) (*image.Gray, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	bus, e := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if e != nil {
		return nil, e
	}
	defer bus.Close()
	if e = bus.AddMatchSignal(dbus.WithMatchInterface("org.freedesktop.portal.Request"), dbus.WithMatchMember("Response")); e != nil {
		return nil, e
	}
	signals := make(chan *dbus.Signal, 16)
	bus.Signal(signals)
	var request dbus.ObjectPath
	if e = bus.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop").CallWithContext(ctx,
		"org.freedesktop.portal.Screenshot.Screenshot", 0, "", map[string]dbus.Variant{}).Store(&request); e != nil {
		return nil, e
	}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case s, ok := <-signals:
			if !ok {
				return nil, fmt.Errorf("disconnected")
			}
			if s.Path != request {
				continue
			}
			path, e := portalFile(s.Body)
			if e != nil {
				return nil, e
			}
			defer os.Remove(path)
			return readImage(path)
		}
	}
}

// portalFile reads the answer of the screenshot portal.
func portalFile(body []any) (string, error) {
	if len(body) < 2 {
		return "", fmt.Errorf("unexpected answer")
	}
	status, _ := body[0].(uint32)
	results, _ := body[1].(map[string]dbus.Variant)
	uri, _ := results["uri"].Value().(string)
	u, e := url.Parse(uri)
	if status != 0 || e != nil || u.Scheme != "file" || u.Path == "" {
		return "", fmt.Errorf("refused or cancelled (%d)", status)
	}
	return u.Path, nil
}
