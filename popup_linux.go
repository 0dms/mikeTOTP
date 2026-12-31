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

// showPopup displays title with each detail line in turn, one second each, as a
// desktop notification that is not kept in the history.
func showPopup(title string, lines ...string) {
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
		for i, line := range lines {
			if i > 0 && lines[i-1] == line {
				time.Sleep(time.Second)
				continue
			}
			if !step(func() error {
				hints := map[string]dbus.Variant{"transient": dbus.MakeVariant(true), "suppress-sound": dbus.MakeVariant(true)}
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
