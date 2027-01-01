package main

import (
	"context"
	"image"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

type bitmapInfo struct {
	size                   uint32
	width, height          int32
	planes, bits           uint16
	compression, imageSize uint32
	xPerMeter, yPerMeter   int32
	used, important        uint32
	colors                 [1]uint32
}

// captureScreens returns one picture of all screens, kept only in memory.
func captureScreens(context.Context) (out []*image.Gray, e error) {
	e = errScreenAccess
	<-onUIThread(func() {
		if setThreadDPI.Find() == nil {
			setThreadDPI.Call(^uintptr(3)) // -4: real pixels on every screen
		}
		metric := func(i uintptr) int32 { v, _, _ := getSystemMetrics.Call(i); return int32(v) }
		x, y, w, h := metric(76), metric(77), metric(78), metric(79) // SM_*VIRTUALSCREEN
		if w <= 0 || h <= 0 || int(w) > maxPixels/int(h) {
			return
		}
		screen, _, _ := getDC.Call(0)
		if screen == 0 {
			return
		}
		defer releaseDC.Call(0, screen)
		dc, _, _ := createCompatibleDC.Call(screen)
		defer deleteDC.Call(dc)
		bitmap, _, _ := createCompatibleBitmap.Call(screen, uintptr(w), uintptr(h))
		if bitmap == 0 {
			return
		}
		defer deleteObject.Call(bitmap)
		old, _, _ := selectObject.Call(dc, bitmap)
		ok, _, _ := bitBlt.Call(dc, 0, 0, uintptr(w), uintptr(h), screen, uintptr(x), uintptr(y), 0x00CC0020|0x40000000) // SRCCOPY, CAPTUREBLT
		selectObject.Call(dc, old)
		if ok == 0 {
			return
		}
		pix := make([]byte, 4*int(w)*int(h))
		defer clear(pix)
		info := bitmapInfo{size: 40, width: w, height: -h, planes: 1, bits: 32} // top row first
		if n, _, _ := getDIBits.Call(screen, bitmap, 0, uintptr(h), uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&info)), 0); int32(n) != h {
			return
		}
		out, e = []*image.Gray{grayFrom(pix, int(w), int(h), 2, 0)}, nil
	})
	return out, e
}

// openFileName is OPENFILENAMEW.
type openFileName struct {
	size            uint32
	owner, instance uintptr
	filter          *uint16
	customFilter    *uint16
	maxCustom       uint32
	filterIndex     uint32
	file            *uint16
	maxFile         uint32
	fileTitle       *uint16
	maxFileTitle    uint32
	initialDir      *uint16
	title           *uint16
	flags           uint32
	fileOffset      uint16
	fileExtension   uint16
	defaultExt      *uint16
	customData      uintptr
	hook            uintptr
	templateName    *uint16
	reserved        uintptr
	reserved2       uint32
	flagsEx         uint32
}

var getOpenFileName = windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetOpenFileNameW")

// pickImage returns the image file the user chooses, if any.
func pickImage() (path string, ok bool) {
	<-onUIThread(func() {
		// Pairs of name and pattern, each ending with NUL, then one more.
		var filter []uint16
		for _, s := range []string{"PNG, JPEG, GIF", "*.png;*.jpg;*.jpeg;*.gif"} {
			u, _ := windows.UTF16FromString(s)
			filter = append(filter, u...)
		}
		filter = append(filter, 0)
		title, _ := windows.UTF16PtrFromString(tr("Choose an image of the QR code"))
		file := make([]uint16, 4096)
		dialog := openFileName{
			filter: &filter[0], filterIndex: 1, file: &file[0], maxFile: uint32(len(file)), title: title,
			flags: 0x1000 | 0x800 | 0x8 | 0x4 | 0x80000, // must exist, keep folder, no read-only, explorer
		}
		dialog.size = uint32(unsafe.Sizeof(dialog))
		r, _, _ := getOpenFileName.Call(uintptr(unsafe.Pointer(&dialog)))
		path, ok = windows.UTF16ToString(file), r != 0
	})
	if ok {
		_, e := os.Stat(path)
		ok = e == nil
	}
	return path, ok
}
