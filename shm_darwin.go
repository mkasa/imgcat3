//go:build darwin

package main

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// macOS has no /dev/shm; POSIX shm_open must be called through libSystem.
// purego lets us do that with CGO_ENABLED=0. Two macOS quirks (verified
// empirically): shm fds reject read(2)/write(2) — the data must go through
// mmap — and fchmod on a shm fd fails with EINVAL, so the mode argument to
// shm_open has to be passed correctly the first time (see shmOpenMode in the
// per-arch files: shm_open is variadic in C, and on darwin/arm64 variadic
// arguments are read from the stack, not registers).

var (
	shmOnce     sync.Once
	shmErr      error
	shmUnlinkFn func(name string) int32
)

func shmInit() error {
	shmOnce.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			shmErr = fmt.Errorf("cannot load libSystem: %w", err)
			return
		}
		purego.RegisterLibFunc(&shmUnlinkFn, lib, "shm_unlink")
		registerShmOpen(lib)
	})
	return shmErr
}

func shmSupported() bool {
	return shmInit() == nil
}

func shmCreate(name string, data []byte) (err error) {
	if err := shmInit(); err != nil {
		return err
	}
	fd := shmOpenMode(name, unix.O_CREAT|unix.O_EXCL|unix.O_RDWR, 0o600)
	if fd < 0 {
		return fmt.Errorf("shm_open(%s) failed", name)
	}
	defer func() {
		unix.Close(int(fd))
		if err != nil {
			_ = shmUnlink(name)
		}
	}()
	if err := unix.Ftruncate(int(fd), int64(len(data))); err != nil {
		return fmt.Errorf("ftruncate: %w", err)
	}
	mem, err := unix.Mmap(int(fd), 0, len(data), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return fmt.Errorf("mmap: %w", err)
	}
	copy(mem, data)
	return unix.Munmap(mem)
}

func shmUnlink(name string) error {
	if err := shmInit(); err != nil {
		return err
	}
	if shmUnlinkFn(name) < 0 {
		return fmt.Errorf("shm_unlink(%s) failed", name)
	}
	return nil
}
