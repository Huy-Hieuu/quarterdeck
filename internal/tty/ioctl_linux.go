package tty

import "syscall"

const (
	getAttr      = syscall.TCGETS
	setAttr      = syscall.TCSETS
	setAttrFlush = syscall.TCSETS + 2 // TCSETSF
)
