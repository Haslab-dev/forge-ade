//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// size returns the Windows console size, falling back to 80x24.
func size() (cols, rows int) {
	cols, rows = 80, 24
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(os.Stdout.Fd()), &info); err == nil {
		w := int(info.Window.Right - info.Window.Left + 1)
		h := int(info.Window.Bottom - info.Window.Top + 1)
		if w > 0 && h > 0 {
			cols, rows = w, h
		}
	}
	return
}

// rawMode enables raw console input on Windows and returns a restore function.
func rawMode() (func(), error) {
	h := windows.Handle(os.Stdin.Fd())
	var orig uint32
	if err := windows.GetConsoleMode(h, &orig); err != nil {
		return nil, err
	}
	raw := orig &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT)
	if err := windows.SetConsoleMode(h, raw); err != nil {
		return nil, err
	}
	return func() { _ = windows.SetConsoleMode(h, orig) }, nil
}
