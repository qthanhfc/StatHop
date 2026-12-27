//go:build darwin || linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"stathop/internal/localui"
	"stathop/internal/userdata"
)

func main() {
	if err := errors.Join(userdata.Move(), userdata.Settle()); err != nil {
		fmt.Fprintln(os.Stderr, "StatHop:", err)
	}
	if err := runDesktop(); err != nil {
		fmt.Fprintln(os.Stderr, "StatHop:", err)
		os.Exit(1)
	}
}

func runControlPanel(openBrowser func(string) error) error {
	keyboard, err := platformKeyboard()
	if err != nil {
		return err
	}
	name, _ := os.Hostname()
	if name == "" {
		name = "StatHop"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return localui.Run(ctx, name, keyboard, openBrowser)
}

func openPanel(address string) error {
	return openWith(browserCommand, address)
}

func openWith(program, address string) error {
	command := exec.Command(program, address)
	if err := command.Start(); err != nil {
		return err
	}
	go command.Wait()
	return nil
}
