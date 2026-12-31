package main

import (
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
)

// for a test: a fall in a library is left to the system, whose report then says where it was
func systemSignals() {
	if os.Getenv("HDS_MIRROR_SYSTEM_SIGNALS") == "" {
		return
	}
	h, _ := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	var action func(sig int32, new, old unsafe.Pointer) int32
	purego.RegisterLibFunc(&action, h, "sigaction")
	for _, s := range []int32{4, 5, 6, 10, 11} {
		note("signal %d is the system's: %d", s, action(s, unsafe.Pointer(new([2]uint64)), nil))
	}
}
