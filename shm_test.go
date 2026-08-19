package main

import "testing"

func TestShmCreateUnlink(t *testing.T) {
	if !shmSupported() {
		t.Skip("POSIX shared memory not supported on this system")
	}
	name, err := newShmName()
	if err != nil {
		t.Fatal(err)
	}
	if len(name) > 30 || name[0] != '/' {
		t.Fatalf("bad shm name %q (macOS caps names at ~31 bytes)", name)
	}
	data := make([]byte, 4096)
	for i := range data {
		data[i] = byte(i)
	}
	if err := shmCreate(name, data); err != nil {
		t.Fatalf("shmCreate: %v", err)
	}
	if err := shmCreate(name, data); err == nil {
		t.Error("O_EXCL violated: duplicate create succeeded")
		_ = shmUnlink(name)
	}
	if err := shmUnlink(name); err != nil {
		t.Fatalf("shmUnlink: %v", err)
	}
}
