package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// readPassword hides what is typed when the input is a console.
func readPassword(prompt string) (string, error) {
	fmt.Print(prompt)
	console := windows.Handle(os.Stdin.Fd())
	var mode uint32
	if windows.GetConsoleMode(console, &mode) == nil {
		if err := windows.SetConsoleMode(console, mode&^windows.ENABLE_ECHO_INPUT); err != nil {
			return "", err
		}
		defer func() {
			_ = windows.SetConsoleMode(console, mode)
			fmt.Println()
		}()
	}
	return readLine()
}
