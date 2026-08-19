//go:build linux

package main

import (
	"os"
)

// On Linux, POSIX shared memory objects are plain files under /dev/shm —
// glibc's shm_open does exactly this — so no syscall gymnastics are needed.

func shmSupported() bool {
	st, err := os.Stat("/dev/shm")
	return err == nil && st.IsDir()
}

func shmCreate(name string, data []byte) error {
	f, err := os.OpenFile("/dev/shm"+name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove("/dev/shm" + name)
		return err
	}
	return f.Close()
}

func shmUnlink(name string) error {
	err := os.Remove("/dev/shm" + name)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
