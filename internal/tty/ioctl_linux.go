package tty

import "syscall"

const (
	getAttr = syscall.TCGETS
	setAttr = syscall.TCSETS
)
