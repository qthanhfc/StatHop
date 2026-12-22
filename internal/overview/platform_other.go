//go:build !windows

package overview

import "os/exec"

func configureCommand(cmd *exec.Cmd) {}
