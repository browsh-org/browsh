package browsh

import (
	"bytes"
	"encoding/binary"
	"io"
	"log/slog"
	"math"
	"net"
	"os"
	"time"
	"unsafe"

	"github.com/gdamore/tcell"
	"golang.org/x/sys/unix"
)

// The Linux console has no mouse support of its own. The mouse is handled by the GPM daemon,
// which doesn't send the usual escape sequences, but has its own protocol over a socket.
// See gpm.h for the details: https://github.com/telmich/gpm

const (
	gpmSocket         = "/dev/gpmctl"
	gpmReconnectDelay = 5 * time.Second

	gpmButtonRight  = 1
	gpmButtonMiddle = 2
	gpmButtonLeft   = 4

	gpmMove = 1
	gpmDrag = 2
	gpmDown = 4
	gpmUp   = 8

	// The kernel's keyboard modifier bits
	gpmModShift = 1
	gpmModCtrl  = 4
	gpmModAlt   = 8
)

type gpmConnect struct {
	EventMask, DefaultMask uint16
	MinMod, MaxMod         uint16
	PID, Console           int32
}

type gpmEvent struct {
	Buttons, Modifiers   uint8
	Console              uint16
	DX, DY, X, Y         int16
	Type, Clicks, Margin int32
	WheelDX, WheelDY     int16
}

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

// GPM can be started or restarted while Browsh is running, so keep trying.
func (s *basicScreen) readConsoleMouse() {
	isFirstFailure := true
	for {
		connection, err := net.Dial("unix", gpmSocket)
		if err == nil {
			isFirstFailure = true
			err = s.readGPM(connection)
			connection.Close()
			s.hidePointer()
		}
		if isFirstFailure {
			slog.Info("No mouse on the Linux console, is GPM running?", "error", err)
			isFirstFailure = false
		}
		time.Sleep(gpmReconnectDelay)
	}
}

func (s *basicScreen) readGPM(connection io.ReadWriter) error {
	request := gpmConnect{
		EventMask: gpmMove | gpmDrag | gpmDown | gpmUp,
		// As in other terminals, holding shift leaves the mouse to the terminal. So that text
		// can still be selected and pasted.
		MaxMod:  math.MaxUint16 &^ gpmModShift,
		PID:     int32(os.Getpid()),
		Console: int32(s.console),
	}
	var buffer bytes.Buffer
	binary.Write(&buffer, binary.NativeEndian, request)
	if _, err := connection.Write(buffer.Bytes()); err != nil {
		return err
	}
	for {
		var event gpmEvent
		if err := binary.Read(connection, binary.NativeEndian, &event); err != nil {
			return err
		}
		s.handleGPMEvent(event)
	}
}

func (s *basicScreen) handleGPMEvent(event gpmEvent) {
	width, height := s.Size()
	if width <= 0 || height <= 0 {
		return
	}
	// GPM counts from 1 and goes past the edges when dragging
	x := min(max(int(event.X)-1, 0), width-1)
	y := min(max(int(event.Y)-1, 0), height-1)
	s.movePointer(x, y)

	var modifiers tcell.ModMask
	if event.Modifiers&gpmModShift != 0 {
		modifiers |= tcell.ModShift
	}
	if event.Modifiers&gpmModCtrl != 0 {
		modifiers |= tcell.ModCtrl
	}
	if event.Modifiers&gpmModAlt != 0 {
		modifiers |= tcell.ModAlt
	}

	if event.WheelDY != 0 {
		wheel := tcell.WheelUp
		steps := int(event.WheelDY)
		if steps < 0 {
			wheel = tcell.WheelDown
			steps = -steps
		}
		for i := 0; i < steps; i++ {
			s.PostEvent(tcell.NewEventMouse(x, y, wheel, modifiers))
		}
		return
	}

	button := tcell.ButtonNone
	// When a button is released then it's the released button that's in the event
	if event.Type&gpmUp == 0 {
		switch {
		case event.Buttons&gpmButtonLeft != 0:
			button = tcell.Button1
		case event.Buttons&gpmButtonMiddle != 0:
			button = tcell.Button2
		case event.Buttons&gpmButtonRight != 0:
			button = tcell.Button3
		}
	}
	mouseEvent := tcell.NewEventMouse(x, y, button, modifiers)
	if event.Type&(gpmDown|gpmUp) != 0 {
		s.PostEventWait(mouseEvent)
	} else {
		// It doesn't matter if some movement is lost when we're too busy
		s.PostEvent(mouseEvent)
	}
}
