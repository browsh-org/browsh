package browsh

import (
	"github.com/gdamore/tcell"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func newTestBasicScreen(backgrounds int) (*basicScreen, tcell.SimulationScreen) {
	simulation := tcell.NewSimulationScreen("UTF-8")
	Expect(simulation.Init()).To(Succeed())
	simulation.SetSize(10, 5)
	return &basicScreen{
		Screen:  simulation,
		palette: newPalette(webPalette, backgrounds),
		glyphs:  allGlyphs,
		console: 1,
	}, simulation
}

func shownColours(simulation tcell.SimulationScreen, x, y int) (tcell.Color, tcell.Color) {
	cells, width, _ := simulation.GetContents()
	fg, bg, _ := cells[y*width+x].Style.Decompose()
	return fg, bg
}

var _ = Describe("Basic screen", func() {
	It("should find the closest palette colours", func() {
		p := newPalette(webPalette, 16)
		for i, hex := range webPalette {
			Expect(p.foreground(tcell.NewHexColor(hex))).To(Equal(tcell.Color(i)))
			Expect(p.background(tcell.NewHexColor(hex))).To(Equal(tcell.Color(i)))
		}
		Expect(p.background(tcell.NewHexColor(0xf8f8f8))).To(Equal(tcell.Color(7)))
		Expect(p.background(tcell.ColorDefault)).To(Equal(tcell.ColorDefault))
	})

	It("should only use the first 8 colours for backgrounds if that is all there is", func() {
		p := newPalette(webPalette, 8)
		Expect(p.background(tcell.NewHexColor(0xffffff))).To(Equal(tcell.Color(7)))
		Expect(p.foreground(tcell.NewHexColor(0xb8b8b8))).To(Equal(tcell.Color(15)))
		Expect(p.background(tcell.NewHexColor(0xb8b8b8))).To(BeNumerically("<", 8))
	})

	It("should not use half blocks when there's no glyph for them", func() {
		s, simulation := newTestBasicScreen(8)
		s.glyphs = latin1Glyphs
		shown := func(top, bottom int32) (rune, tcell.Color, tcell.Color) {
			s.SetCell(0, 0, tcell.StyleDefault.
				Background(tcell.NewHexColor(top)).Foreground(tcell.NewHexColor(bottom)), '▄')
			s.Show()
			mainc, _, _, _ := s.GetContent(0, 0)
			fg, bg := shownColours(simulation, 0, 0)
			return mainc, fg, bg
		}
		mainc, _, bg := shown(0xffffff, 0xffffff)
		Expect(mainc).To(Equal(' '))
		Expect(bg).To(Equal(tcell.Color(7)))
		// Not available as a background
		mainc, fg, _ := shown(0x707070, 0x989898)
		Expect(mainc).To(Equal('█'))
		Expect(fg).To(Equal(tcell.Color(8)))
		s.glyphs = asciiGlyphs
		mainc, _, _ = shown(0x707070, 0x989898)
		Expect(mainc).To(Equal(' '))
	})

	It("should replace characters there's no glyph for", func() {
		for r, replacement := range map[rune]rune{
			'a': 'a', 'č': 'c', 'Ž': 'Z', '’': '\'', '“': '"', '—': '-', '…': '.', '│': '|',
			'●': '*', 'ł': 'l', 'ﬁ': 'f', '漢': '?', '\u00a0': ' ', '\u200b': ' ',
		} {
			Expect(glyphSet(asciiGlyphs).replace(r)).To(Equal(replacement), string(r))
		}
		Expect(glyphSet(latin1Glyphs).replace('é')).To(Equal('é'))
	})

	It("should keep text apart from its background", func() {
		for _, p := range []*palette{
			newPalette(webPalette, 16), newPalette(webPalette, 8), newPalette(standardPalette, 16),
		} {
			for fg := int32(0); fg < 256; fg += 15 {
				for bg := int32(0); bg < 256; bg += 15 {
					if fg == bg {
						continue
					}
					newFg, newBg := p.text(tcell.NewRGBColor(fg, fg, fg), tcell.NewRGBColor(bg, bg, bg))
					Expect(newFg).ToNot(Equal(newBg), "%d on %d", fg, bg)
				}
			}
		}
	})

	It("should show the pointer without changing the content", func() {
		s, simulation := newTestBasicScreen(16)
		white := tcell.NewHexColor(0xffffff)
		s.SetCell(2, 1, tcell.StyleDefault.Foreground(white).Background(white), '▄')
		s.movePointer(2, 1)
		_, bg := shownColours(simulation, 2, 1)
		Expect(bg).To(Equal(tcell.ColorBlack))
		mainc, _, style, _ := s.GetContent(2, 1)
		_, bg, _ = style.Decompose()
		Expect(mainc).To(Equal('▄'))
		Expect(bg).To(Equal(tcell.Color(7)))
		s.movePointer(3, 1)
		_, bg = shownColours(simulation, 2, 1)
		Expect(bg).To(Equal(tcell.Color(7)))
	})

	It("should set bright colours on the Linux console", func() {
		ti, err := linuxTerminfo(webPalette)
		Expect(err).ToNot(HaveOccurred())
		Expect(ti.TParm(ti.SetFg, 4)).To(Equal("\x1b[34m"))
		Expect(ti.TParm(ti.SetFg, 12)).To(Equal("\x1b[1;34m"))
		Expect(ti.TParm(ti.SetBg, 12)).To(Equal("\x1b[5;44m"))
		Expect(ti.EnterCA).To(HavePrefix("\x1b%G\x1b]P0000000\x1b]P1b03030"))
		Expect(ti.EnterCA).To(HaveSuffix("\x1b]Pfb8b8b8"))
	})

	It("should set bright colours on other basic terminals", func() {
		ti, err := vtTerminfo()
		Expect(err).ToNot(HaveOccurred())
		Expect(ti.TParm(ti.SetFg, 12)).To(Equal("\x1b[94m"))
		Expect(ti.TParm(ti.SetBg, 4)).To(Equal("\x1b[44m"))
		Expect(ti.TParm(ti.SetBg, 12)).To(Equal("\x1b[104m"))
	})
})
