package main

/*
#cgo LDFLAGS: -framework Foundation
#include <stdlib.h>
char *preferredLanguages(void);
*/
import "C"
import (
	"strings"
	"unsafe"
)

// systemLanguage follows System Settings, including a choice for this app only.
func systemLanguage() string {
	s := C.preferredLanguages()
	defer C.free(unsafe.Pointer(s))
	return chooseLanguage(strings.Split(C.GoString(s), "\n"))
}
