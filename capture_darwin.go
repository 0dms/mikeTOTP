package main

/*
#cgo LDFLAGS: -framework Cocoa -framework CoreGraphics -framework UniformTypeIdentifiers
#include <stdlib.h>
#include <string.h>
typedef struct { int width, height; unsigned char *pixels; } screenshot;
int captureScreens(screenshot *out, int max);
char *pickImage(const char *title, const char *button);
*/
import "C"
import (
	"context"
	"errors"
	"image"
	"unsafe"
)

// captureScreens returns a picture of each screen, kept only in memory. The
// first time, macOS asks the user for permission.
func captureScreens(context.Context) ([]*image.Gray, error) {
	var shots [16]C.screenshot
	n := C.captureScreens(&shots[0], C.int(len(shots)))
	if n < 0 {
		return nil, errors.New("mikeTOTP is not allowed to see the screen. Allow it in System Settings > Privacy & Security > Screen Recording, then reopen mikeTOTP and scan again. You can also open a saved image of the code.")
	}
	var out []*image.Gray
	for _, s := range shots[:n] {
		size := C.size_t(s.width) * C.size_t(s.height)
		g := image.NewGray(image.Rect(0, 0, int(s.width), int(s.height)))
		copy(g.Pix, unsafe.Slice((*byte)(unsafe.Pointer(s.pixels)), int(size)))
		C.memset_s(unsafe.Pointer(s.pixels), size, 0, size)
		C.free(unsafe.Pointer(s.pixels))
		out = append(out, g)
	}
	return out, nil
}

// pickImage returns the image file the user chooses, if any.
func pickImage() (string, bool) {
	title, button := C.CString(tr("Choose an image of the QR code")), C.CString(tr("Open"))
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(button))
	path := C.pickImage(title, button)
	if path == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(path))
	return C.GoString(path), true
}
