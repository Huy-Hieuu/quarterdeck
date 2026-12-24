package main

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"
)

func openPTY() (master *os.File, slave string, err error) {
	if master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0); err != nil {
		return
	}
	var name [128]byte
	for req, p := range map[uintptr]unsafe.Pointer{syscall.TIOCPTYGRANT: nil, syscall.TIOCPTYUNLK: nil, syscall.TIOCPTYGNAME: unsafe.Pointer(&name)} {
		if err = control(master, req, p); err != nil {
			return
		}
	}
	return master, string(name[:bytes.IndexByte(name[:], 0)]), nil
}
