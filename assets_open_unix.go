//go:build unix

package minify

import "syscall"

// O_NONBLOCK prevents a swapped FIFO from blocking before the handle is checked.
const assetOpenFlags = syscall.O_RDONLY | syscall.O_NONBLOCK | syscall.O_NOFOLLOW
