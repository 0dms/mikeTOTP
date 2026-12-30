package main

/*
#include <stdlib.h>
void showPopup(const char *title, const char *lines);
*/
import "C"
import (
	"strings"
	"unsafe"
)

const popupSupported = true

// showPopup displays title with each detail line in turn, one second each.
func showPopup(title string, lines ...string) {
	t, l := C.CString(title), C.CString(strings.Join(lines, "\n"))
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(l))
	C.showPopup(t, l)
}
