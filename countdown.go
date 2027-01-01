package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"
	"strings"
	"sync"
	"time"
)

var (
	ringColor   = color.NRGBA{24, 139, 150, 255}
	ringWarning = color.NRGBA{214, 64, 64, 255}
	ringTrack   = color.NRGBA{140, 140, 140, 90}
)

// ringImage draws a circle whose given fraction, clockwise from the top, is
// filled. Width is the thickness relative to the size.
func ringImage(size int, fraction, width float64, warn bool) *image.NRGBA {
	const sub = 4
	fill := ringColor
	if warn {
		fill = ringWarning
	}
	outer := float64(size) / 2
	inner := outer - width*float64(size)
	im := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			filled, track := 0.0, 0.0
			for i := range sub * sub {
				dx := float64(x) + (float64(i%sub)+0.5)/sub - outer
				dy := float64(y) + (float64(i/sub)+0.5)/sub - outer
				if d := math.Hypot(dx, dy); d > outer || d < inner {
					continue
				}
				turn := math.Atan2(dx, -dy) / (2 * math.Pi)
				if turn < 0 {
					turn++
				}
				if turn < fraction {
					filled++
				} else {
					track++
				}
			}
			a := filled*float64(fill.A) + track*float64(ringTrack.A)
			if a == 0 {
				continue
			}
			mix := func(f, t uint8) uint8 {
				return uint8((filled*float64(fill.A)*float64(f) + track*float64(ringTrack.A)*float64(t)) / a)
			}
			im.SetNRGBA(x, y, color.NRGBA{mix(fill.R, ringTrack.R), mix(fill.G, ringTrack.G), mix(fill.B, ringTrack.B), uint8(a / (sub * sub))})
		}
	}
	return im
}

const ringSteps = 24

// ringIcon is a menu icon. The few different ones are kept.
var ringIcons sync.Map

type ringKey struct {
	step int
	warn bool
}

func (k ringKey) icon() []byte {
	if b, ok := ringIcons.Load(k); ok {
		return b.([]byte)
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, ringImage(32, float64(k.step)/ringSteps, 0.2, k.warn))
	b := platformIcon(buf.Bytes(), 32)
	ringIcons.Store(k, b)
	return b
}

// ringAt describes the circle for codes of this period.
func ringAt(now time.Time, period time.Duration) ringKey {
	left := period - time.Duration(now.UnixNano()%int64(period))
	step := int(math.Ceil(float64(left) / float64(period) * ringSteps))
	return ringKey{step, left < expiringSoon}
}

// shortcutLabel shows a normalized shortcut as the system writes it.
func shortcutLabel(shortcut, goos string) string {
	parts := strings.Split(shortcut, "+")
	for i, p := range parts[:len(parts)-1] {
		if goos == "darwin" {
			parts[i] = map[string]string{"FN": "fn ", "CTRL": "⌃", "ALT": "⌥", "SHIFT": "⇧", "SUPER": "⌘"}[p]
			continue
		}
		if p == "SUPER" && goos == "windows" {
			p = "WIN"
		}
		if p == "SHIFT" && language == "fr" {
			p = "MAJ"
		}
		parts[i] = p[:1] + strings.ToLower(p[1:]) + "+"
	}
	return strings.Join(parts, "")
}

type rowItem interface {
	SetTitle(string)
	SetIcon([]byte)
}

// accountRow is the menu item of an account.
type accountRow struct {
	item       rowItem
	name, note string // the note is the shortcut, or why there is none
	period     time.Duration

	shownRing ringKey
	shownNote string
}

// title places note, or else the usual one, after the name.
func (r *accountRow) title(note string) string {
	if note == "" {
		note = r.note
	}
	name := r.name
	if runtime.GOOS == "linux" {
		name = strings.ReplaceAll(name, "_", "__") // a single one marks a key
	}
	switch {
	case note == "":
		return name
	case runtime.GOOS == "windows":
		return name + "\t" + note // right-aligned
	default:
		return name + "    " + note
	}
}

// accountRows keeps the circles and the copied note up to date.
type accountRows struct {
	always bool // update even if the menu does not seem open

	mu       sync.Mutex
	rows     []*accountRow
	openTill time.Time
	copied   string
	until    time.Time
}

func (a *accountRows) set(rows []*accountRow) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rows = rows
	a.refresh(time.Now())
}

// setCopied marks the account whose code is on the clipboard, if any.
func (a *accountRows) setCopied(name string, until time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.copied, a.until = name, until
	a.refresh(time.Now())
}

// refresh changes only what differs. The caller holds the lock, so no item is
// used after set has dropped it.
func (a *accountRows) refresh(now time.Time) {
	for _, r := range a.rows {
		note := ""
		if left := a.until.Sub(now); r.name == a.copied && left > 0 {
			note = tr("Copied · %d s", roundSeconds(min(left, r.period)))
		}
		if note != r.shownNote {
			r.shownNote = note
			r.item.SetTitle(r.title(note))
		}
		if k := ringAt(now, r.period); k != r.shownRing {
			r.shownRing = k
			r.item.SetIcon(k.icon())
		}
	}
}

// openFor is how long the menu is assumed to stay open, as closing it is not
// reported.
const openFor = 2 * time.Minute

func (a *accountRows) run(ctx context.Context, opened <-chan struct{}) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		isOpen := false
		select {
		case <-ctx.Done():
			return
		case <-opened:
			isOpen = true
		case <-tick.C:
		}
		now := time.Now()
		a.mu.Lock()
		if isOpen {
			a.openTill = now.Add(openFor)
		}
		if a.always || now.Before(a.openTill) {
			a.refresh(now)
		}
		a.mu.Unlock()
	}
}
