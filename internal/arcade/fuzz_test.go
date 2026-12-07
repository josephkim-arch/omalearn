package arcade

import (
	"fmt"
	"math/rand/v2"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// TestRandomPlay mashes random keys with random pauses: no panics, frames
// always well-formed, Result always valid.
func TestRandomPlay(t *testing.T) {
	keys := []string{"enter", "space", "up", "down", "backspace", "tab", "ctrl+w", "ctrl+u",
		"1", "2", "3", "4", "5", "9", "h", "k", "j", "t", "s", "c", "P", "M", "N", "K", "J", "x", "-", "'", "?", "q"}
	extra := []tea.KeyPressMsg{{Code: tea.KeyUp, Mod: tea.ModShift}, {Code: tea.KeyDown, Mod: tea.ModShift},
		{Code: tea.KeyHome}, {Code: tea.KeyEnd}, {Code: tea.KeyPgUp}, {Code: tea.KeyPgDown}, {Code: 'é', Text: "é"}}
	for _, info := range Games() {
		for seed := int64(1); seed <= 4; seed++ {
			r := rand.New(rand.NewPCG(uint64(seed), 99))
			g := New(info.ID, theme.Fallback, realCmds(t), 0, seed)
			d := newDriver(g)
			for i := 0; i < 4000 && !g.Done(); i++ {
				switch n := r.IntN(10); {
				case n < 5:
					d.tick(1 + r.IntN(20))
				case n < 9:
					d.key(keys[r.IntN(len(keys))])
				default:
					d.c.Update(extra[r.IntN(len(extra))])
				}
				if i%50 == 0 {
					checkView(t, g, 20+r.IntN(140), 6+r.IntN(50), fmt.Sprintf("%s seed %d step %d", info.ID, seed, i))
				}
			}
			if res := g.Result(); res.Game != info.ID || res.Summary == "" || res.Score < 0 {
				t.Fatalf("%s: bad result %+v", info.ID, res)
			}
		}
	}
}
