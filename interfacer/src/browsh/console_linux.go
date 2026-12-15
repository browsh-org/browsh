package browsh

import (
	"log/slog"
	"math"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The number of the virtual console that we're running on, eg 3 for /dev/tty3. Or 0 if we're
// not on one, but in a terminal emulator for instance.
func currentConsole() int {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return 0
	}
	defer tty.Close()
	device, err := unix.IoctlGetUint32(int(tty.Fd()), unix.TIOCGDEV)
	if err != nil {
		return 0
	}
	major, minor := unix.Major(uint64(device)), unix.Minor(uint64(device))
	if major != 4 || minor > 63 {
		return 0
	}
	return int(minor)
}

// How many of the 16 colours can be used for backgrounds, and what the font has glyphs for
func consoleCapabilities() (int, glyphSet) {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return 8, asciiGlyphs
	}
	defer tty.Close()
	backgrounds := 16
	// A font with 512 glyphs uses the bit that's otherwise for bright backgrounds. And without
	// a framebuffer, so in VGA text mode, the console blinks instead.
	glyphCount, err := consoleGlyphCount(tty)
	if err != nil || glyphCount > 256 || !hasFramebuffer() {
		backgrounds = 8
	}
	glyphs, err := consoleGlyphs(tty)
	if err != nil {
		slog.Error("Couldn't get the glyphs of the console's font", "error", err)
		glyphs = asciiGlyphs
	}
	return backgrounds, glyphs
}

func hasFramebuffer() bool {
	_, err := os.Stat("/sys/class/graphics/fb0")
	return err == nil
}

func consoleIoctl(tty *os.File, request uintptr, argument unsafe.Pointer) error {
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, tty.Fd(), request, uintptr(argument))
	if errno != 0 {
		return errno
	}
	return nil
}

// See console_font_op in the kernel's linux/kd.h
func consoleGlyphCount(tty *os.File) (int, error) {
	const (
		kdFontOp  = 0x4b72
		fontOpGet = 1
	)
	// Without a place for the data we only get the properties. The sizes are upper limits.
	font := struct {
		op, flags            uint32
		width, height, count uint32
		data                 unsafe.Pointer
	}{op: fontOpGet, width: 64, height: 128, count: 512}
	err := consoleIoctl(tty, kdFontOp, unsafe.Pointer(&font))
	return int(font.count), err
}

// See unimapdesc in the kernel's linux/kd.h
func consoleGlyphs(tty *os.File) (glyphSet, error) {
	const getUnicodeMap = 0x4b66
	type entry struct {
		unicode, position uint16
	}
	entries := make([]entry, math.MaxUint16)
	request := struct {
		count   uint16
		entries *entry
	}{count: math.MaxUint16, entries: &entries[0]}
	if err := consoleIoctl(tty, getUnicodeMap, unsafe.Pointer(&request)); err != nil {
		return nil, err
	}
	available := make(map[rune]bool, request.count)
	for _, entry := range entries[:request.count] {
		available[rune(entry.unicode)] = true
	}
	return func(r rune) bool { return asciiGlyphs(r) || available[r] }, nil
}
