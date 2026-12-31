package main

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
)

const popupSupported = true

// notification is the one on screen. Each popup replaces the previous one.
var notification struct {
	sync.Mutex
	id uint32
}

var popupCount atomic.Int64 // lets an older popup notice a newer one

// displayPopup shows title with each step in turn, one second each, as a
// desktop notification that is not kept in the history.
func displayPopup(title string, steps []popupStep) {
	popup := popupCount.Add(1)
	go func() {
		bus, e := dbus.SessionBus()
		if e != nil {
			fmt.Fprintln(os.Stderr, "Could not show the popup:", e)
			return
		}
		o := bus.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
		// step runs f unless a newer popup has taken over.
		step := func(f func() error) bool {
			notification.Lock()
			defer notification.Unlock()
			if popupCount.Load() != popup {
				return false
			}
			if e := f(); e != nil {
				fmt.Fprintln(os.Stderr, "Could not show the popup:", e)
				return false
			}
			return true
		}
		for i, s := range steps {
			if i > 0 && steps[i-1] == s {
				time.Sleep(time.Second)
				continue
			}
			if !step(func() error {
				hints := map[string]dbus.Variant{"transient": dbus.MakeVariant(true), "suppress-sound": dbus.MakeVariant(true)}
				line := s.text
				if s.seconds >= 0 {
					line = fmt.Sprintf("%s · valid for %d s", s.text, s.seconds)
					hints["image-data"] = dbus.MakeVariant(notificationImage(s))
				}
				return o.Call("org.freedesktop.Notifications.Notify", 0, "mikeTOTP", notification.id, "miketotp",
					title, line, []string{}, hints, int32(5000)).Store(&notification.id)
			}) {
				return
			}
			time.Sleep(time.Second)
		}
		step(func() error {
			id := notification.id
			notification.id = 0
			return o.Call("org.freedesktop.Notifications.CloseNotification", 0, id).Err
		})
	}()
}

// imageData is the picture format of desktop notifications.
type imageData struct {
	Width, Height, Stride int32
	Alpha                 bool
	Bits, Channels        int32
	Data                  []byte
}

func notificationImage(s popupStep) imageData {
	im := ringImage(64, s.fraction, 0.12, s.seconds < 4)
	return imageData{64, 64, int32(im.Stride), true, 8, 4, im.Pix}
}
