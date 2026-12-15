package browsh

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("Firefox profile", func() {
	It("should disable the safe mode prompt once, keeping other preferences", func() {
		profile, err := os.MkdirTemp("", "browsh-profile")
		Expect(err).ToNot(HaveOccurred())
		defer os.RemoveAll(profile)
		path := filepath.Join(profile, "user.js")
		Expect(os.WriteFile(path, []byte(`user_pref("a", 1);`), 0o600)).To(Succeed())
		Expect(disableSafeModePrompt(profile)).To(Succeed())
		Expect(disableSafeModePrompt(profile)).To(Succeed())
		content, _ := os.ReadFile(path)
		Expect(string(content)).To(Equal(
			"user_pref(\"a\", 1);\nuser_pref(\"toolkit.startup.max_resumed_crashes\", -1);\n"))
	})
})
