//go:build !windows

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// size returns the terminal size via TIOCGWINSZ, falling back to 80x24.
func size() (cols, rows int) {
	cols, rows = 80, 24
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err == nil && ws.Col > 0 && ws.Row > 0 {
		cols, rows = int(ws.Col), int(ws.Row)
	}
	return
}

// rawMode turns off canonical mode, echo, ISIG, ICRNL, IXON, OPOST so each
// keystroke arrives immediately without echo or Enter-buffering.
func rawMode() (func(), error) {
	fd := int(os.Stdin.Fd())
	orig, err := getTermios(fd)
	if err != nil {
		return nil, err
	}
	raw := *orig
	raw.Lflag &^= unix.ICANON | unix.ECHO | unix.ISIG
	raw.Iflag &^= unix.ICRNL | unix.IXON
	raw.Oflag &^= unix.OPOST
	raw.Cc[unix.VMIN] = 1
	raw.Cc[unix.VTIME] = 0
	if err := setTermios(fd, &raw); err != nil {
		return nil, err
	}
	return func() { _ = setTermios(fd, orig) }, nil
}
