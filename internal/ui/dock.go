package ui

// The docked chrome: every screen's header sits on the row directly above its
// content and the key hints on the row directly under it, both in the
// content's own columns, wherever that is on the terminal. Content that fills
// the terminal has them on its first and last row.

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// docked finishes a frame of a.h rows: the header on row top ("" crumb: none,
// Home's big logo is one) and the key hints, with the current note, on row
// bot, in the w columns from x. Under 80 columns the text may run on to the
// screen's edge.
func (a *App) docked(rows []string, x, w, top, bot int, crumb string, pairs ...string) string {
	if a.w < 80 {
		w = a.w - x
	}
	a.fx.head, a.fx.foot = [4]int{}, [4]int{x, bot, w, 1}
	if crumb != "" {
		a.fx.head = [4]int{x, top, w, 1}
		splice(rows, []string{a.header(crumb, w)}, x, top, a.w, a.w)
	}
	splice(rows, []string{a.footer(w, pairs...)}, x, bot, a.w, a.w)
	return strings.Join(rows, "\n")
}

// centred is a screen of one block, at most a.h-2 rows, in the middle of the
// terminal. card (x, y, w, h in the block) is what the chrome docks to: all of
// it, or the part beside DHH. It returns the block's column and first row too.
func (a *App) centred(block []string, card [4]int, crumb string, pairs ...string) (frame string, x, y int) {
	bw := 0
	for _, l := range block {
		bw = max(bw, lipgloss.Width(l))
	}
	x, y = max(0, (a.w-bw)/2), 1+max(0, (a.h-2-len(block))/2)
	rows := make([]string, a.h)
	for i, l := range block {
		rows[y+i] = strings.Repeat(" ", x) + l
	}
	top := y + card[1]
	return a.docked(rows, x+card[0], card[2], top-1, top+card[3], crumb, pairs...), x, y
}

// header is the badge and the crumb in w cells. A crumb that doesn't fit loses
// its leading " › " segments to "…", so the current place stays whole.
func (a *App) header(crumb string, w int) string {
	badge := a.sty.badge.Render("omalearn")
	return exact(" "+badge+" "+a.fitCrumb(crumb, w-3-lipgloss.Width(badge)), w)
}

// footer is the key hints in w cells and, at the right, the current note. The
// last hint ("esc home") is the last to go; a note too long to sit beside it
// stands alone and may run on past w.
func (a *App) footer(w int, pairs ...string) string {
	if !a.noteActive() {
		return exact(" "+a.sty.keysFitKeepLast(w-2, pairs...), w)
	}
	note := a.sty.ok.Render(a.note)
	keys := a.sty.keysFitKeepLast(w-5-lipgloss.Width(note), pairs...)
	if keys == "" {
		return " " + note
	}
	return " " + keys + strings.Repeat(" ", w-2-lipgloss.Width(keys)-lipgloss.Width(note)) + note + " "
}
