//go:build darwin && arm64

package main

import "github.com/ebitengine/purego"

// shm_open is variadic: int shm_open(const char *, int, ...). On Apple's
// arm64 ABI, variadic arguments are passed on the stack, so a naive 3-arg
// call leaves the mode argument in a register where va_arg never looks and
// the object is created with garbage permissions (verified empirically: the
// terminal then cannot reopen it, and fchmod on a shm fd is EINVAL on macOS).
// Padding the call to nine arguments places the ninth past the eight argument
// registers (x0–x7), i.e. exactly at the top of the stack where va_arg reads
// the mode.

var shmOpenPadded func(name string, flags int32, p3, p4, p5, p6, p7, p8 int32, mode uint32) int32

func registerShmOpen(lib uintptr) {
	purego.RegisterLibFunc(&shmOpenPadded, lib, "shm_open")
}

func shmOpenMode(name string, flags int, mode uint32) int32 {
	return shmOpenPadded(name, int32(flags), 0, 0, 0, 0, 0, 0, mode)
}
