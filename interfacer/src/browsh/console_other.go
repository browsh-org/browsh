//go:build !linux

package browsh

// Only Linux has consoles that need special treatment

func currentConsole() int {
	return 0
}

func consoleCapabilities() (int, glyphSet) {
	return 8, asciiGlyphs
}

func (s *basicScreen) readConsoleMouse() {}
