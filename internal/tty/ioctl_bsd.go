//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package tty

import "syscall"

const (
	getAttr      = syscall.TIOCGETA
	setAttr      = syscall.TIOCSETA
	setAttrFlush = syscall.TIOCSETAF
)
