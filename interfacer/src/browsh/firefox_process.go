package browsh

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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
