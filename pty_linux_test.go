package main

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

func openPTY() (master *os.File, slave string, err error) {
	if master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0); err != nil {
		return
	}
	var n, unlock int32
	if err = control(master, syscall.TIOCSPTLCK, unsafe.Pointer(&unlock)); err == nil {
		err = control(master, syscall.TIOCGPTN, unsafe.Pointer(&n))
	}
	return master, fmt.Sprint("/dev/pts/", n), err
}
