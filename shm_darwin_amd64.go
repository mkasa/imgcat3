//go:build darwin && amd64

package main

import "github.com/ebitengine/purego"

// On x86-64, the System V calling convention passes variadic integer
// arguments in the same registers as named ones, so a plain 3-argument call
// delivers the mode correctly.

var shmOpenFn func(name string, flags int32, mode uint32) int32

func registerShmOpen(lib uintptr) {
	purego.RegisterLibFunc(&shmOpenFn, lib, "shm_open")
}

func shmOpenMode(name string, flags int, mode uint32) int32 {
	return shmOpenFn(name, int32(flags), mode)
}
