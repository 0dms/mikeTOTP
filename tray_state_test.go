package main

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestShortcutSet(t *testing.T) {
	active := map[string]func(){}
	ctxs := map[string]context.Context{}
	registered := 0
	var fired []string
	set := newShortcutSet(func(ctx context.Context, k string, fire func()) error {
		if k == "CTRL+9" {
			return errors.New("taken")
		}
		registered++
		active[k], ctxs[k] = fire, ctx
		return nil
	}, func(name string) { fired = append(fired, name) })

	set.update(t.Context(), []Account{{Name: "a", Hotkey: "CTRL+1"}, {Name: "b", Hotkey: "CTRL+2"}, {Name: "none"}})
	active["CTRL+1"]()
	// Swap the two shortcuts: nothing is registered again.
	set.update(t.Context(), []Account{{Name: "a", Hotkey: "CTRL+2"}, {Name: "b", Hotkey: "CTRL+1"}})
	active["CTRL+1"]()
	if registered != 2 || !slices.Equal(fired, []string{"a", "b"}) {
		t.Fatalf("registered %d, fired %v", registered, fired)
	}
	// Change one, remove the other, and fail one.
	failed := set.update(t.Context(), []Account{{Name: "a", Hotkey: "F5"}, {Name: "c", Hotkey: "CTRL+9"}})
	if ctxs["CTRL+1"].Err() == nil || ctxs["CTRL+2"].Err() == nil || ctxs["F5"].Err() != nil {
		t.Fatal("old shortcuts not released or new one released")
	}
	if !failed["c"] || len(failed) != 1 {
		t.Fatalf("failed: %v", failed)
	}
	active["CTRL+1"]() // late event from a released shortcut
	if len(fired) != 2 {
		t.Fatal("released shortcut fired")
	}
	set.capture = func(k string) bool { return k == "F5" }
	active["F5"]()
	if len(fired) != 2 {
		t.Fatal("captured shortcut also fired")
	}
}
