package browsh

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/gdamore/tcell"
	"github.com/gdamore/tcell/terminfo"
)

const basicTerminfoName = "browsh-basic"

// DEC terminals, eg vt220, and terminals that explicitly say they have 16 colours
var basicTermRegex = regexp.MustCompile(`^vt\d|-16color$`)

// basicScreen is a screen for terminals with 16 colours: the Linux console and terminals
// that present themselves as a DEC VT. Left to themselves such terminals either ignore true
// colours or approximate them very badly.
//
// It also draws a mouse pointer, as nothing else does that on the Linux console once an
// application handles the mouse.
type basicScreen struct {
	tcell.Screen
	palette *palette
	glyphs  glyphSet
	// The virtual console we're running on, 0 if we're not on one
	console int

	mutex              sync.Mutex
	isPointerVisible   bool
	pointerX, pointerY int
	startMouse         sync.Once
}

// Returns nil for terminals that should just use true colours
func newBasicScreen() (tcell.Screen, error) {
	var ti *terminfo.Terminfo
	var err error
	term := os.Getenv("TERM")
	isBasicTerm := basicTermRegex.MatchString(term)
	s := &basicScreen{console: currentConsole()}
	switch {
	// TERM is also "linux" when connected from a Linux console through SSH
	case s.console > 0 || term == "linux":
		// This is all that's certain without knowing the console's font
		backgrounds := 8
		s.glyphs = latin1Glyphs
		if s.console > 0 {
			backgrounds, s.glyphs = consoleCapabilities()
		}
		s.palette = newPalette(webPalette, backgrounds)
		ti, err = linuxTerminfo(webPalette)
	// This is an explicit choice, so it doesn't matter what COLORTERM says
	case isBasicTerm:
		s.palette = newPalette(standardPalette, 16)
		s.glyphs = allGlyphs
		ti, err = vtTerminfo()
	default:
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(term, "vt") {
		s.glyphs = asciiGlyphs
	}
	terminfo.AddTerminfo(ti)
	os.Setenv("TERM", basicTerminfoName)
	os.Setenv("TCELL_TRUECOLOR", "disable")
	s.Screen, err = tcell.NewScreen()
	if err != nil {
		return nil, err
	}
	return s, nil
}

func basicTerminfo(base string) (*terminfo.Terminfo, error) {
	original, err := terminfo.LookupTerminfo(base)
	if err != nil {
		return nil, err
	}
	ti := *original
	ti.Name = basicTerminfoName
	ti.Aliases = nil
	ti.Colors = 16
	ti.SetFgBg = ""
	ti.SetFgRGB, ti.SetBgRGB, ti.SetFgBgRGB = "", "", ""
	return &ti, nil
}

func linuxTerminfo(colours [16]int32) (*terminfo.Terminfo, error) {
	ti, err := basicTerminfo("linux")
	if err != nil {
		return nil, err
	}
	// The console makes a foreground bright with the bold attribute and a background bright
	// with the blink attribute.
	ti.SetFg = "\x1b[%?%p1%{8}%<%t3%p1%d%e1;3%p1%{8}%-%d%;m"
	ti.SetBg = "\x1b[%?%p1%{8}%<%t4%p1%d%e5;4%p1%{8}%-%d%;m"
	var setPalette strings.Builder
	for i, hex := range colours {
		fmt.Fprintf(&setPalette, "\x1b]P%x%06x", i, hex)
	}
	// Also make sure that it's in UTF-8 mode
	ti.EnterCA = "\x1b%G" + setPalette.String() + ti.EnterCA
	ti.ExitCA += "\x1b]R"
	return ti, nil
}

func vtTerminfo() (*terminfo.Terminfo, error) {
	// Terminals have the xterm mouse protocol even when they call themselves a vt220
	ti, err := basicTerminfo("xterm")
	if err != nil {
		return nil, err
	}
	ti.SetFg = "\x1b[%?%p1%{8}%<%t3%p1%d%e9%p1%{8}%-%d%;m"
	ti.SetBg = "\x1b[%?%p1%{8}%<%t4%p1%d%e10%p1%{8}%-%d%;m"
	return ti, nil
}

func (s *basicScreen) EnableMouse() {
	s.Screen.EnableMouse()
	if s.console > 0 {
		s.startMouse.Do(func() { go s.readConsoleMouse() })
	}
}

func (s *basicScreen) SetCell(x, y int, style tcell.Style, ch ...rune) {
	if len(ch) > 0 {
		s.SetContent(x, y, ch[0], ch[1:], style)
	} else {
		s.SetContent(x, y, ' ', nil, style)
	}
}

func (s *basicScreen) SetContent(x, y int, mainc rune, combc []rune, style tcell.Style) {
	fg, bg, _ := style.Decompose()
	if mainc == '▄' && !s.glyphs('▄') {
		mainc, bg = ' ', averageColour(fg, bg)
	}
	switch {
	case mainc == '▄':
		fg, bg = s.palette.foreground(fg), s.palette.background(bg)
	case mainc == ' ':
		mainc, fg, bg = s.blank(fg, bg)
	default:
		mainc = s.glyphs.replace(mainc)
		fg, bg = s.palette.text(fg, bg)
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.Screen.SetContent(x, y, mainc, combc, style.Foreground(fg).Background(bg))
}

// If a colour can't be used for backgrounds then use it for the foreground of a full block
func (s *basicScreen) blank(fg, bg tcell.Color) (rune, tcell.Color, tcell.Color) {
	background := s.palette.background(bg)
	if isTrueColour(bg) && s.glyphs('█') {
		if best := s.palette.foreground(bg); int(best) >= s.palette.backgrounds {
			return '█', best, background
		}
	}
	return ' ', s.palette.foreground(fg), background
}

func (s *basicScreen) GetContent(x, y int) (rune, []rune, tcell.Style, int) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.Screen.GetContent(x, y)
}

// Show draws the pointer only for as long as it takes to update the terminal, so that
// nothing else ever sees it as a part of the content.
func (s *basicScreen) Show() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	width, height := s.Screen.Size()
	if !s.isPointerVisible || s.pointerX >= width || s.pointerY >= height {
		s.Screen.Show()
		return
	}
	mainc, combc, style, _ := s.Screen.GetContent(s.pointerX, s.pointerY)
	fg, bg, _ := style.Decompose()
	pointer := mainc
	if pointer == '▄' {
		pointer = ' '
	} else if pointer == '█' {
		pointer, bg = ' ', fg
	}
	pointerBg := s.palette.contrasting(bg)
	pointerFg := s.palette.contrasting(pointerBg)
	pointerStyle := tcell.StyleDefault.Foreground(pointerFg).Background(pointerBg)
	s.Screen.SetContent(s.pointerX, s.pointerY, pointer, combc, pointerStyle)
	s.Screen.Show()
	s.Screen.SetContent(s.pointerX, s.pointerY, mainc, combc, style)
}

func (s *basicScreen) movePointer(x, y int) {
	s.mutex.Lock()
	hasMoved := !s.isPointerVisible || x != s.pointerX || y != s.pointerY
	s.isPointerVisible = true
	s.pointerX, s.pointerY = x, y
	s.mutex.Unlock()
	if hasMoved {
		s.Show()
	}
}

func (s *basicScreen) hidePointer() {
	s.mutex.Lock()
	s.isPointerVisible = false
	s.mutex.Unlock()
	s.Show()
}
