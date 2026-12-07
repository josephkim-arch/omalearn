// Package mascot draws omalearn's mascot: a 28×14 half-block pixel-art
// portrait of long-haired DHH (28×28 square pixels), with wavy shoulder-length
// chestnut hair swept back off a high forehead, blue-green eyes, toothy grin,
// salt-and-pepper beard with a silver chin patch, and a black crewneck tee.
package mascot

import (
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

type Mood int

const (
	Idle Mood = iota
	Happy
	Cheer
	Think
	Oops
	Sleep
	Wow
	Wave
)

// Moods lists every mood, for tests and previews.
var Moods = []Mood{Idle, Happy, Cheer, Think, Oops, Sleep, Wow, Wave}

func (m Mood) String() string {
	switch m {
	case Happy:
		return "happy"
	case Cheer:
		return "cheer"
	case Think:
		return "think"
	case Oops:
		return "oops"
	case Sleep:
		return "sleep"
	case Wow:
		return "wow"
	case Wave:
		return "wave"
	}
	return "idle"
}

const (
	artW = 28
	artH = 14 // 28×28 square pixels rendered via half-blocks (▀/▄/█)
)

// Width is the fixed width of every Art frame, in cells.
func Width() int { return artW }

// Height is the fixed height of every Art frame, in lines.
func Height() int { return artH }

// mark is a 1-cell overlay glyph drawn in the empty outer margin around the portrait.
type mark struct {
	y, x int
	r    rune
}

// spriteFrame is a 28×28 colour-keyed pixel grid plus optional margin marks.
type spriteFrame struct {
	px    []string
	marks []mark
}

// basePixels is the 28×28 long-haired DHH portrait (Happy: gleaming toothy smile).
var basePixels = []string{
	".............DHH............", // 00: hair crown
	".........DD.HHHHHD..........", // 01: off-center swept part
	"........HHLHHHHDDHH.........", // 02: wavy volume
	".......HHHHLLHHHDDHH........", // 03: thick waves
	"......HHDLmSSSmmsHHHH.......", // 04: hairline off broad forehead
	"......HDLSSSSSSSSsHHHD......", // 05: high forehead
	".....HHHmSSSSSSSSmDHHH......", // 06: open forehead
	"....DBHLSSSSSSSSSmDHLHH.....", // 07: temples swept back
	"....HBHLSSSSSSSSSmDHBHH.....", // 08: upper brow
	"....HHDmBBBmmSSBBBmHHDHH....", // 09: eyebrows
	"...DHHDmSSSmSSSmSSmDHDHHH...", // 10: upper lids
	"...DHHDmsWeEWSSWeEWsHHDHHD..", // 11: blue-green eyes
	"....DHDmmssmmSmmssmmHLHHHH..", // 12: laugh crinkles
	"....DHDsSSSmSSSmSSSsDHHHDD..", // 13: cheeks + nose bridge
	"...HHHDsSSSmSSSmSSSsDLHHD...", // 14: nose tip
	"...HDHDmSSmssmssmSSmDLHHD...", // 15: smile folds
	"..HDKHDBmmbBBBBBbmmBHHHHDD..", // 16: cheeks + upper beard
	"..D.DHKDBBBBBBBBBBBbDDHDHD..", // 17: mustache
	"...KDDDKBPPWWWWPPBBDKHHHHH..", // 18: toothy DHH smile
	"....HHDKBbPPPPPPbBBDKHDDDD..", // 19: lower lip
	"...DDHDDKBbmsmsmbBBDDHDHHD..", // 20: beard framing smile
	"...HHHHDDDBbBrrBbBDKHHHHK...", // 21: chin salt-and-pepper stubble
	"...DDDHDDDBrGGrGBBDKHHHHHH..", // 22: chin beard edge
	"..KKDDDDD.DBbBbBD.HDDDDDHD..", // 23: jawline
	"KKKKDHDDHH.smSSms.DDHDDDKKKK", // 24: neck + shoulder locks
	"KKKKKDDDDD.mSSSSm.DHDDDKKKKK", // 25: neck into crewneck
	"KKKKKKKKKTTmmSSmmTTKKKDKKKKK", // 26: black crewneck collar
	"KKKKKKKKKKKTTTTTTKKKKKKKKKKK", // 27: black t-shirt chest
}

type pxPatch struct {
	y, x int
	s    string
}

func patchPx(base []string, ps ...pxPatch) []string {
	g := make([][]byte, len(base))
	for i, r := range base {
		g[i] = []byte(r)
	}
	for _, p := range ps {
		copy(g[p.y][p.x:], p.s)
	}
	out := make([]string, len(g))
	for i, r := range g {
		out[i] = string(r)
	}
	return out
}

var (
	pxIdle = patchPx(basePixels,
		pxPatch{18, 8, "BBbPPPPbBB"},
		pxPatch{19, 8, "KBbbbbbbBB"},
	)
	pxIdleShimmer = patchPx(pxIdle,
		pxPatch{2, 9, "LL"},
		pxPatch{3, 12, "gL"},
		pxPatch{12, 20, "Lg"},
	)
	pxIdleBlink = patchPx(pxIdle,
		pxPatch{11, 8, "mssssSSssss"},
	)
	pxHappy      = basePixels
	pxHappyShine = patchPx(basePixels,
		pxPatch{2, 9, "gL"},
		pxPatch{3, 11, "gL"},
		pxPatch{18, 10, "PWWWWP"},
	)
	pxWaveWink = patchPx(basePixels,
		pxPatch{11, 15, "msss"},
	)
	// Subtle Home ambient portrait poses (shoulders on rows 26-27 stay anchored).
	pxHomeBreeze1 = patchPx(basePixels,
		pxPatch{0, 12, "DHHL"},
		pxPatch{2, 9, "gL"},
		pxPatch{3, 6, "HHHHgLL"},
		pxPatch{17, 2, "DD."},
		pxPatch{22, 22, "LH"},
	)
	pxHomeBreeze2 = patchPx(basePixels,
		pxPatch{1, 13, "HLH"},
		pxPatch{3, 11, "Lg"},
		pxPatch{12, 20, "Lg"},
		pxPatch{14, 20, "DgLHHD"},
		pxPatch{18, 23, "LH"},
		pxPatch{21, 4, "LH"},
	)
	pxHomeBlink = patchPx(basePixels,
		pxPatch{11, 8, "mssssSSssss"},
	)
	pxHomeGlance = patchPx(basePixels,
		pxPatch{2, 10, "gL"},
		pxPatch{11, 9, "WEeWSSWEeW"},
	)
	pxHomeWink = patchPx(basePixels,
		pxPatch{11, 15, "msss"},
		pxPatch{18, 10, "PWWWWP"},
	)
	pxHomeRelax = patchPx(basePixels,
		pxPatch{2, 9, "gL"},
		pxPatch{12, 20, "Lg"},
		pxPatch{18, 9, "bPPWWPPbBB"},
	)
	pxCheer = patchPx(basePixels,
		pxPatch{11, 8, "msBBmSSmBBs"},
		pxPatch{18, 8, "BPWWWWWWPB"},
		pxPatch{19, 8, "BPRRRRRPPB"},
	)
	pxCheerAlt = patchPx(basePixels,
		pxPatch{2, 9, "gL"},
		pxPatch{11, 8, "msBBmSSmBBs"},
		pxPatch{18, 8, "BPPWWWWPPB"},
		pxPatch{19, 8, "BPRRRRPPBB"},
	)
	pxThink = patchPx(basePixels,
		pxPatch{8, 15, "BBB"},
		pxPatch{9, 15, "SSS"},
		pxPatch{10, 15, "SSS"},
		pxPatch{11, 8, "msWWeSSWWeS"},
		pxPatch{18, 8, "BBbmPPPbBB"},
		pxPatch{19, 8, "KBbbbbbbBB"},
	)
	pxThinkBlink = patchPx(pxThink,
		pxPatch{11, 8, "mssssSSssss"},
	)
	pxOops = patchPx(basePixels,
		pxPatch{10, 8, "mBmmSSSSmmBm"},
		pxPatch{11, 8, "mmBBSSSSBBmm"},
		pxPatch{18, 8, "BBbPRPRbBB"},
		pxPatch{19, 8, "KBbbbbbbBB"},
	)
	pxOopsWide = patchPx(basePixels,
		pxPatch{10, 8, "msWeEWSSWeEW"},
		pxPatch{18, 8, "BBbPRPRbBB"},
		pxPatch{19, 8, "KBbbbbbbBB"},
	)
	pxSleep = patchPx(basePixels,
		pxPatch{11, 8, "msBBmSSmBBs"},
		pxPatch{18, 8, "BBbmPPmbBB"},
		pxPatch{19, 8, "KBbbbbbbBB"},
	)
	pxSleepSnore = patchPx(pxSleep,
		pxPatch{18, 8, "BBbmRRmbBB"},
	)
	pxWow = patchPx(basePixels,
		pxPatch{8, 8, "BBBmSSmBBB"},
		pxPatch{9, 8, "mSSSSSSSSm"},
		pxPatch{10, 8, "msWeEWSSWeEW"},
		pxPatch{11, 8, "msWeEWSSWeEW"},
		pxPatch{18, 8, "BBbmRRRmbB"},
		pxPatch{19, 8, "KBbmRRRmbB"},
	)
	pxWowBig = patchPx(pxWow,
		pxPatch{2, 9, "gL"},
		pxPatch{18, 8, "BBbRRRRRbB"},
		pxPatch{19, 8, "KBbRRRRRbB"},
	)
)

var frames = map[Mood][]spriteFrame{
	Idle: {
		{px: pxIdle},
		{px: pxIdleShimmer},
		{px: pxIdle},
		{px: pxIdleBlink},
	},
	Happy: {
		{px: pxHappy},
		{px: pxHappyShine},
		{px: pxHappy},
		{px: pxHappyShine, marks: []mark{{1, 25, '✦'}}},
	},
	Cheer: {
		{px: pxCheer, marks: []mark{{0, 2, '✦'}, {1, 25, '+'}, {3, 1, '·'}}},
		{px: pxCheerAlt, marks: []mark{{1, 1, '·'}, {0, 24, '✦'}, {3, 26, '+'}}},
		{px: pxCheer, marks: []mark{{0, 3, '+'}, {1, 26, '✦'}, {2, 1, '*'}}},
		{px: pxCheerAlt, marks: []mark{{1, 2, '✦'}, {0, 25, '·'}, {2, 26, '*'}}},
	},
	Think: {
		{px: pxThink, marks: []mark{{1, 24, '·'}}},
		{px: pxThink, marks: []mark{{1, 24, '·'}, {1, 25, '°'}}},
		{px: pxThink, marks: []mark{{1, 24, '·'}, {1, 25, '°'}, {1, 26, '?'}}},
		{px: pxThinkBlink, marks: []mark{{1, 24, '·'}, {1, 25, '°'}, {1, 26, '?'}}},
	},
	Oops: {
		{px: pxOops, marks: []mark{{3, 25, '\''}}},
		{px: pxOops, marks: []mark{{4, 25, '\''}}},
		{px: pxOops, marks: []mark{{5, 25, ','}}},
		{px: pxOopsWide},
	},
	Sleep: {
		{px: pxSleep, marks: []mark{{2, 24, 'z'}}},
		{px: pxSleep, marks: []mark{{1, 25, 'Z'}, {2, 24, 'z'}}},
		{px: pxSleepSnore, marks: []mark{{1, 25, 'Z'}, {0, 26, 'z'}}},
	},
	Wow: {
		{px: pxWow, marks: []mark{{1, 25, '!'}}},
		{px: pxWowBig, marks: []mark{{0, 26, '!'}}},
		{px: pxWow, marks: []mark{{1, 25, '!'}}},
	},
	Wave: {
		{px: pxHappy},
		{px: pxHappyShine, marks: []mark{{1, 25, '✦'}}},
		{px: pxHappy},
		{px: pxWaveWink},
	},
}

// homeFrames are subtle ambient portrait poses for the main Home screen:
// rest, soft hair breeze A/B, natural blink, subtle glance right, warm wink,
// and relaxed smile. Rows 26-27 (crewneck shoulders) stay identical across all
// poses so the portrait stays firmly anchored to the panel border.
var homeFrames = []spriteFrame{
	{px: pxHappy},       // 0: rest
	{px: pxHomeBreeze1}, // 1: soft crown/left hair wave
	{px: pxHomeBreeze2}, // 2: soft right hair wave & sheen
	{px: pxHomeBlink},   // 3: natural closed-eye blink
	{px: pxHomeGlance},  // 4: subtle 1-px eye glance right
	{px: pxHomeWink},    // 5: quick friendly wink
	{px: pxHomeRelax},   // 6: soft relaxed smile
}

var homeFaceChips = []string{
	"[◕‿◕]", // 0: rest
	"[◕‿◕]", // 1: breeze 1
	"[◕‿◕]", // 2: breeze 2
	"[─‿─]", // 3: blink
	"[◔‿◔]", // 4: glance
	"[◕‿─]", // 5: wink
	"[◕◡◕]", // 6: relaxed smile
}

func getHome(f int) spriteFrame {
	f %= len(homeFrames)
	if f < 0 {
		f += len(homeFrames)
	}
	return homeFrames[f]
}

// HomeFrames returns the number of subtle Home ambient poses.
func HomeFrames() int { return len(homeFrames) }

func get(m Mood, f int) spriteFrame {
	fs, ok := frames[m]
	if !ok {
		fs = frames[Idle]
	}
	f %= len(fs)
	if f < 0 {
		f += len(fs)
	}
	return fs[f]
}

// Frames returns how many distinct frames a mood has.
func Frames(m Mood) int {
	if fs, ok := frames[m]; ok {
		return len(fs)
	}
	return len(frames[Idle])
}

// Art returns a plain frame: exactly Height() lines of exactly Width() cells.
// Any frame number is valid (it wraps); unknown moods draw Idle.
func Art(m Mood, frame int) []string { return artOf(get(m, frame)) }

// HomeArt returns a plain Home ambient pose (Height() lines × Width() cells).
func HomeArt(pose int) []string { return artOf(getHome(pose)) }

func artOf(sf spriteFrame) []string {
	mm := map[[2]int]rune{}
	for _, mk := range sf.marks {
		mm[[2]int{mk.y, mk.x}] = mk.r
	}
	out := make([]string, artH)
	for cy := 0; cy < artH; cy++ {
		top, bot := sf.px[cy*2], sf.px[cy*2+1]
		var b strings.Builder
		for cx := 0; cx < artW; cx++ {
			if r, ok := mm[[2]int{cy, cx}]; ok {
				b.WriteRune(r)
				continue
			}
			tc, bc := top[cx], bot[cx]
			switch {
			case tc == '.' && bc == '.':
				b.WriteByte(' ')
			case tc != '.' && bc == '.':
				b.WriteRune('▀')
			case tc == '.' && bc != '.':
				b.WriteRune('▄')
			case tc == bc:
				b.WriteRune('█')
			default:
				b.WriteRune('▀')
			}
		}
		out[cy] = b.String()
	}
	return out
}

// Glyph is one coloured cell of the mascot. Nil Bg = transparent.
type Glyph struct {
	R      rune
	Fg, Bg color.Color
	Bold   bool
}

// spritePalette maps pixel keys to realistic portrait colours gently
// harmonized with the active Omarchy theme.
func spritePalette(p theme.Palette) map[byte]color.Color {
	c := lipgloss.Color
	rgb := func(r, g, b uint8) color.Color { return color.RGBA{r, g, b, 255} }
	tint := func(base color.Color, toward string, amt float64) color.Color {
		return mix(base, c(toward), amt)
	}
	// On very dark backgrounds lift the black crewneck slightly so shoulders read clearly.
	tee := rgb(20, 20, 26)
	if p.Dark {
		tee = tint(rgb(24, 25, 32), p.Accent, 0.08)
	}
	return map[byte]color.Color{
		'K': tee,
		'T': tint(rgb(40, 42, 52), p.Accent, 0.12),
		'D': tint(rgb(54, 31, 18), p.Yellow, 0.06),
		'H': tint(rgb(96, 56, 28), p.Yellow, 0.08),
		'L': tint(rgb(138, 86, 46), p.Yellow, 0.10),
		'g': tint(rgb(168, 114, 66), p.Yellow, 0.12),
		's': rgb(186, 126, 100),
		'm': rgb(222, 160, 128),
		'S': rgb(244, 188, 156),
		'P': tint(rgb(198, 106, 102), p.Red, 0.08),
		'R': tint(rgb(146, 66, 68), p.Red, 0.10),
		'W': rgb(248, 244, 234),
		'E': tint(rgb(64, 140, 134), p.Cyan, 0.14),
		'e': rgb(28, 58, 58),
		'B': rgb(84, 60, 46),
		'b': rgb(122, 94, 76),
		'G': rgb(164, 162, 158),
		'r': rgb(124, 114, 104),
	}
}

func faceColor(m Mood, p theme.Palette) string {
	switch m {
	case Happy, Cheer:
		return p.Green
	case Oops:
		return p.Red
	case Think:
		return p.Yellow
	case Wow:
		return p.Cyan
	}
	return p.Foreground
}

// hairColor is the chestnut-brown hue for compact UI accents (Face brackets).
func hairColor(p theme.Palette) color.Color {
	return mix(color.RGBA{138, 86, 46, 255}, lipgloss.Color(p.Yellow), 0.15)
}

// ink is a palette hue pulled to theme.MinColor against the background:
// small marks (sparks, z's, tears, wave hand) are single cells and vanish
// below that on several Omarchy themes.
func ink(p theme.Palette, hex string) string { return p.Readable(hex, theme.MinColor) }

func isBox(r rune) bool { return r >= 0x2500 && r <= 0x259F }

// Glyphs returns a frame as coloured cells (Height() rows × Width() cols).
func Glyphs(m Mood, frame int, p theme.Palette) [][]Glyph {
	return glyphsOf(get(m, frame), frame, p)
}

// HomeGlyphs returns a Home ambient pose as coloured cells.
func HomeGlyphs(pose int, p theme.Palette) [][]Glyph {
	return glyphsOf(getHome(pose), pose, p)
}

func glyphsOf(sf spriteFrame, frame int, p theme.Palette) [][]Glyph {
	pal := spritePalette(p)
	c := lipgloss.Color
	sparks := []color.Color{c(ink(p, p.Yellow)), c(ink(p, p.Magenta)), c(ink(p, p.Cyan))}
	zs, tears, marks, dim := c(ink(p, p.Blue)), c(ink(p, p.Cyan)), c(ink(p, p.Yellow)), c(p.Subtle())

	mm := map[[2]int]rune{}
	for _, mk := range sf.marks {
		mm[[2]int{mk.y, mk.x}] = mk.r
	}

	out := make([][]Glyph, artH)
	for cy := 0; cy < artH; cy++ {
		top, bot := sf.px[cy*2], sf.px[cy*2+1]
		row := make([]Glyph, artW)
		for cx := 0; cx < artW; cx++ {
			if r, ok := mm[[2]int{cy, cx}]; ok {
				cell := Glyph{R: r}
				switch r {
				case 'z', 'Z':
					cell.Fg = zs
				case '\'', ',':
					cell.Fg, cell.Bold = tears, true
				case '?', '!':
					cell.Fg, cell.Bold = marks, true
				case '·', '°':
					cell.Fg = dim
				default:
					cell.Fg, cell.Bold = sparks[(cx+cy+frame%3+3)%len(sparks)], true
				}
				row[cx] = cell
				continue
			}
			tc, bc := top[cx], bot[cx]
			tcol, bcol := pal[tc], pal[bc]
			switch {
			case tcol == nil && bcol == nil:
				row[cx] = Glyph{R: ' '}
			case tcol != nil && bcol == nil:
				row[cx] = Glyph{R: '▀', Fg: tcol}
			case tcol == nil && bcol != nil:
				row[cx] = Glyph{R: '▄', Fg: bcol}
			case tc == bc:
				row[cx] = Glyph{R: '█', Fg: tcol, Bg: tcol}
			default:
				row[cx] = Glyph{R: '▀', Fg: tcol, Bg: bcol}
			}
		}
		out[cy] = row
	}
	return out
}

// renderGlyphs styles a row of cells, merging runs with equal style.
func renderGlyphs(row []Glyph) string {
	var b strings.Builder
	var run []rune
	var cur Glyph
	flush := func() {
		if len(run) == 0 {
			return
		}
		st := lipgloss.NewStyle()
		if cur.Fg != nil {
			st = st.Foreground(cur.Fg)
		}
		if cur.Bg != nil {
			st = st.Background(cur.Bg)
		}
		if cur.Bold {
			st = st.Bold(true)
		}
		if cur.Fg == nil && cur.Bg == nil && !cur.Bold {
			b.WriteString(string(run))
		} else {
			b.WriteString(st.Render(string(run)))
		}
		run = run[:0]
	}
	for _, g := range row {
		if g.Fg != cur.Fg || g.Bg != cur.Bg || g.Bold != cur.Bold {
			flush()
			cur = g
			cur.R = 0
		}
		run = append(run, g.R)
	}
	flush()
	return b.String()
}

var faceChips = map[Mood][]string{
	Idle:  {"[◕‿◕]", "[◕‿◕]", "[◕‿◕]", "[─‿─]"},
	Happy: {"[^‿^]", "[^◡^]", "[^‿^]", "[^◡^]"},
	Cheer: {"[^▽^]", "[^◡^]", "[^▽^]", "[^◡^]"},
	Think: {"[◔_◔]", "[◔_◔]", "[◔_◔]", "[─_─]"},
	Oops:  {"[>~<]", "[>~<]", "[>~<]", "[◉~◉]"},
	Sleep: {"[─‿─]", "[─‿─]", "[─o─]"},
	Wow:   {"[◉o◉]", "[◎O◎]", "[◉O◉]"},
	Wave:  {"[◕‿◕]", "[◕◡◕]", "[◕‿◕]", "[◕◡◕]"},
}

// FacePlain is a compact 5-cell chip of the mascot's expression ("[◕‿◕]")
// for narrow terminals where the full 28×14 portrait doesn't fit.
func FacePlain(m Mood, frame int) string {
	cs, ok := faceChips[m]
	if !ok {
		cs = faceChips[Idle]
	}
	f := frame % len(cs)
	if f < 0 {
		f += len(cs)
	}
	return cs[f]
}

// Face is FacePlain styled for the plain background: brackets in DHH's
// chestnut hair hue and the face in the mood's hue, both pulled to
// theme.MinColor on the background (the chip sits in text rows).
func Face(m Mood, frame int, p theme.Palette) string {
	hue := faceColor(m, p)
	if m == Sleep {
		hue = p.Subtle()
	}
	return styleFace(FacePlain(m, frame), hue, p)
}

// HomeFacePlain is the compact 5-cell expression matching a Home ambient pose.
func HomeFacePlain(pose int) string {
	f := pose % len(homeFaceChips)
	if f < 0 {
		f += len(homeFaceChips)
	}
	return homeFaceChips[f]
}

// HomeFace styles HomeFacePlain for the plain background.
func HomeFace(pose int, p theme.Palette) string {
	return styleFace(HomeFacePlain(pose), p.Foreground, p)
}

func styleFace(plain, hue string, p theme.Palette) string {
	c := []rune(plain)
	hair := legible(hairColor(p), lipgloss.Color(p.Background), lipgloss.Color(p.Foreground))
	body := lipgloss.NewStyle().Foreground(hair)
	face := lipgloss.NewStyle().Foreground(lipgloss.Color(ink(p, hue))).Bold(true)
	return body.Render("[") + face.Render(string(c[1:4])) + body.Render("]")
}

// Render returns the frame styled with the palette, Height() lines joined by "\n".
func Render(m Mood, frame int, p theme.Palette) string {
	return renderFrame(Glyphs(m, frame, p))
}

// HomeRender renders a subtle Home ambient pose styled with the palette.
func HomeRender(pose int, p theme.Palette) string {
	return renderFrame(HomeGlyphs(pose, p))
}

func renderFrame(gs [][]Glyph) string {
	var lines []string
	for _, row := range gs {
		lines = append(lines, renderGlyphs(row))
	}
	return strings.Join(lines, "\n")
}

// legible pulls the colour toward fg (10% steps) until it has
// faceContrast against the background, or as much as fg itself has.
func legible(face, screen, fg color.Color) color.Color {
	c := face
	for i := 1; i <= 10 && contrast(c, screen) < faceContrast; i++ {
		c = mix(face, fg, float64(i)/10)
	}
	return c
}

// faceContrast is the least contrast of compact face chips against their surface.
const faceContrast = 3.0

// contrast is the WCAG contrast ratio of two colours.
func contrast(a, b color.Color) float64 {
	l := func(c color.Color) float64 {
		r, g, bl, _ := c.RGBA()
		f := func(v uint32) float64 {
			x := float64(v) / 65535
			if x <= 0.03928 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*f(r) + 0.7152*f(g) + 0.0722*f(bl)
	}
	la, lb := l(a), l(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// mix blends a toward b by t (0..1).
func mix(a, b color.Color, t float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	l := func(x, y uint32) uint8 { return uint8((float64(x)*(1-t) + float64(y)*t) / 257) }
	return color.RGBA{l(ar, br), l(ag, bg), l(ab, bb), 255}
}
