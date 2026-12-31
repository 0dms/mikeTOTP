package main

/*
#include <stdlib.h>
void showPopup(const char *title, const char *lines);
*/
import "C"
import (
	"fmt"
	"strings"
	"unsafe"
)

const popupSupported = true

// displayPopup shows title with each step in turn, one second each.
func displayPopup(title string, steps []popupStep) {
	lines := make([]string, len(steps))
	for i, s := range steps {
		lines[i] = fmt.Sprintf("%d\t%.4f\t%s", s.seconds, s.fraction, s.text)
	}
	t, l := C.CString(title), C.CString(strings.Join(lines, "\n"))
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(l))
	C.showPopup(t, l)
}
