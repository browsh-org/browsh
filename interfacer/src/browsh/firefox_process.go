package browsh

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// The Firefox that we've started ourselves, if any
type firefoxInstance struct {
	process *os.Process
	exited  chan struct{}
}

var ownFirefox atomic.Pointer[firefoxInstance]

func trackFirefox(command *exec.Cmd) *firefoxInstance {
	instance := &firefoxInstance{process: command.Process, exited: make(chan struct{})}
	ownFirefox.Store(instance)
	return instance
}

// A Firefox that outlives Browsh prevents Browsh from starting again, so make sure it's gone.
func stopFirefox(isQuitting bool) {
	instance := ownFirefox.Load()
	if instance == nil {
		return
	}
	// It has already been asked to quit
	if isQuitting && instance.waitForExit(3*time.Second) {
		return
	}
	slog.Info("Firefox is still running, terminating it")
	// Not supported on Windows, so there it's just killed
	if instance.process.Signal(syscall.SIGTERM) == nil && instance.waitForExit(3*time.Second) {
		return
	}
	instance.process.Kill()
}

func (f *firefoxInstance) waitForExit(limit time.Duration) bool {
	select {
	case <-f.exited:
		return true
	case <-time.After(limit):
		return false
	}
}

// After a few unclean exits Firefox asks whether to start in safe mode. Nobody can see nor
// answer that when it's headless, so it would hang forever.
func disableSafeModePrompt(profilePath string) error {
	const pref = "toolkit.startup.max_resumed_crashes"
	path := filepath.Join(profilePath, "user.js")
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if strings.Contains(string(existing), pref) {
		return nil
	}
	content := string(existing)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += fmt.Sprintf("user_pref(%q, -1);\n", pref)
	return os.WriteFile(path, []byte(content), 0o600)
}
