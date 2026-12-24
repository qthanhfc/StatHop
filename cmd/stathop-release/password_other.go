//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
)

// readPassword hides what is typed when the input is a terminal.
func readPassword(prompt string) (string, error) {
	fmt.Print(prompt)
	stty := func(mode string) error {
		command := exec.Command("stty", mode)
		command.Stdin = os.Stdin
		return command.Run()
	}
	if stty("-echo") == nil {
		defer func() {
			_ = stty("echo")
			fmt.Println()
		}()
	}
	return readLine()
}
