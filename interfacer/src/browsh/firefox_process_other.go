//go:build !linux

package browsh

import "os/exec"

func dieWithBrowsh(command *exec.Cmd) {}
