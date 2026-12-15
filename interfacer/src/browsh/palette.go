package browsh

import (
	"math"
	"sync"

	"github.com/gdamore/tcell"
)

// Colours in 16-colour palettes, as 0xRRGGBB, in ANSI order.
var (
	// What terminals without a redefinable palette most commonly use.
	standardPalette = [16]int32{
		0x000000, 0xaa0000, 0x00aa00, 0xaa5500, 0x0000aa, 0xaa00aa, 0x00aaaa, 0xaaaaaa,
		0x555555, 0xff5555, 0x55ff55, 0xffff55, 0x5555ff, 0xff55ff, 0x55ffff, 0xffffff,
	}
	// The Linux console lets us choose the colours. Web pages are mostly greys and muted
	// colours, so spend the 16 slots on those rather than on saturated primaries. Only the
	// first 8 can always be used for backgrounds, so those are the usual backgrounds of text.
	webPalette = [16]int32{
		0x000000, 0xb03030, 0x3f8f3f, 0xf0d080, 0x2a4d8f, 0x484848, 0xdce0e6, 0xffffff,
		0x848484, 0xf07060, 0x8fd08f, 0xa0703a, 0x5a9cf0, 0x90508c, 0x3a8f9a, 0xb8b8b8,
	}
)

const (
	// Each channel is reduced to this many bits to look colours up in a table
	lookupBits = 5
	lookupSize = 1 << (3 * lookupBits)
	// The lightness differences between which text is kept apart from its background
	minTextContrast = 0.15
	maxTextContrast = 0.3
)

// Oklab is a perceptual colour space: distances in it match how different colours look.
type oklab struct {
	l, a, b float64
}

func toOklab(hex int32) oklab {
	linear := func(channel int32) float64 {
		c := float64(channel&0xff) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	r, g, b := linear(hex>>16), linear(hex>>8), linear(hex)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return oklab{
		l: 0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		a: 1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		b: 0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

func (c oklab) distance(other oklab) float64 {
	l, a, b := c.l-other.l, c.a-other.a, c.b-other.b
	return l*l + a*a + b*b
}

// palette maps true colours to the closest of the few colours a terminal has.
type palette struct {
	colours [16]oklab
	// Some terminals can only use the first 8 colours for backgrounds
	backgrounds int
	// The lightest colour that can be used for both text and backgrounds
	white tcell.Color

	mutex            sync.Mutex
	foregroundLookup [lookupSize]int8
	backgroundLookup [lookupSize]int8
}

func newPalette(colours [16]int32, backgrounds int) *palette {
	p := &palette{backgrounds: backgrounds}
	for i, hex := range colours {
		p.colours[i] = toOklab(hex)
	}
	for i := range p.foregroundLookup {
		p.foregroundLookup[i] = -1
		p.backgroundLookup[i] = -1
	}
	p.white = p.background(tcell.NewHexColor(0xffffff))
	return p
}

func isTrueColour(c tcell.Color) bool {
	return c != tcell.ColorDefault && c&tcell.ColorIsRGB != 0
}

// Colours that are already from the palette, or are the terminal's default, are kept.
func (p *palette) foreground(c tcell.Color) tcell.Color {
	return p.lookup(c, &p.foregroundLookup, len(p.colours))
}

func (p *palette) background(c tcell.Color) tcell.Color {
	return p.lookup(c, &p.backgroundLookup, p.backgrounds)
}

func (p *palette) lookup(c tcell.Color, table *[lookupSize]int8, count int) tcell.Color {
	if !isTrueColour(c) {
		return c
	}
	const max = 1<<lookupBits - 1
	r, g, b := c.RGB()
	r, g, b = r>>(8-lookupBits), g>>(8-lookupBits), b>>(8-lookupBits)
	key := r<<(2*lookupBits) | g<<lookupBits | b
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if table[key] < 0 {
		wanted := toOklab(r*255/max<<16 | g*255/max<<8 | b*255/max)
		table[key] = int8(p.closest(wanted, count, func(oklab) bool { return true }))
	}
	return tcell.Color(table[key])
}

func averageColour(a, b tcell.Color) tcell.Color {
	if !isTrueColour(a) || !isTrueColour(b) {
		return b
	}
	r1, g1, b1 := a.RGB()
	r2, g2, b2 := b.RGB()
	return tcell.NewRGBColor((r1+r2)/2, (g1+g2)/2, (b1+b2)/2)
}

// Returns -1 if no colour is allowed
func (p *palette) closest(wanted oklab, count int, isAllowed func(oklab) bool) int {
	best, bestDistance := -1, math.Inf(1)
	for i, candidate := range p.colours[:count] {
		if distance := wanted.distance(candidate); distance < bestDistance && isAllowed(candidate) {
			best, bestDistance = i, distance
		}
	}
	return best
}

// Text and its background can end up as the same, or nearly the same, palette colour. So
// pick another text colour when that loses the contrast that the page had.
func (p *palette) text(fg, bg tcell.Color) (tcell.Color, tcell.Color) {
	newFg, newBg := p.foreground(fg), p.background(bg)
	if !isTrueColour(fg) || !isTrueColour(bg) {
		return newFg, newBg
	}
	wanted := toOklab(fg.Hex())
	difference := wanted.l - toOklab(bg.Hex()).l
	if math.Abs(difference) < 0.02 {
		return newFg, newBg
	}
	contrast := math.Min(math.Max(math.Abs(difference), minTextContrast), maxTextContrast)
	bgLightness := p.colours[newBg].l
	isReadable := func(c oklab) bool {
		if difference < 0 {
			return bgLightness-c.l >= contrast
		}
		return c.l-bgLightness >= contrast
	}
	if isReadable(p.colours[newFg]) {
		return newFg, newBg
	}
	if i := p.closest(wanted, len(p.colours), isReadable); i >= 0 {
		return tcell.Color(i), newBg
	}
	// There's nothing lighter or darker enough, so go the other way
	return p.contrasting(newBg), newBg
}

// Black or white, whichever stands out the most
func (p *palette) contrasting(c tcell.Color) tcell.Color {
	if c >= 0 && int(c) < len(p.colours) && p.colours[c].l > 0.6 {
		return tcell.ColorBlack
	}
	return p.white
}
