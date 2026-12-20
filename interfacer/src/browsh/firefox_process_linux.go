package browsh

import (
	"os/exec"
	"runtime"
	"syscall"
)

// Have the kernel terminate Firefox when Browsh dies without being able to clean up, eg when
// it crashes. The signal is tied to the thread that starts Firefox, so that thread has to be
// kept for as long as Firefox runs.
func dieWithBrowsh(command *exec.Cmd) {
	runtime.LockOSThread()
	command.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}
