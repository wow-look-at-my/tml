package widgets

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/widget"
)

// revealed draws one glyph on a fill, lays a reveal over it, and reads the cell back.
func revealed(r *reveal) cell.Cell {
	buf := cell.NewBuffer(1, 1)
	c := buf.Canvas(nil).Grounded(cell.RGB(1, 2, 3))
	c.Text(0, 0, "x", cell.Style{Fg: cell.RGB(200, 0, 0), Bg: cell.RGB(9, 9, 9)})
	r.Overlay(c)
	return buf.At(0, 0)
}

// Away from the pointer the cells go back to the fill behind them. On the pointer the content is drawn as it is.
func TestRevealShowsItsContentOnlyWhileHovered(t *testing.T) {
	r := &reveal{on: true}
	away := revealed(r)
	assert.Equal(t, " ", away.Text)
	assert.Equal(t, cell.Style{Bg: cell.RGB(1, 2, 3)}, away.Style)

	r.SetState(widget.State{Hovered: true})
	on := revealed(r)
	assert.Equal(t, "x", on.Text)
	assert.Equal(t, cell.RGB(200, 0, 0), on.Style.Fg)
}

// Off, the reveal is the frame without it.
func TestRevealOffShowsTheContentAlways(t *testing.T) {
	assert.Equal(t, "x", revealed(&reveal{on: false}).Text)
}

func TestRevealReadsItsAttribute(t *testing.T) {
	native := build(t, "Reveal", map[string]string{"on": "false"})
	r, ok := native.(*reveal)
	require.True(t, ok)
	assert.False(t, r.on)
	assert.True(t, build(t, "Reveal", nil).(*reveal).on)
	_, err := tryBuild("Reveal", map[string]string{"on": "maybe"})
	require.Error(t, err)
	assert.Equal(t, 0, r.Insets().Horizontal())
	w, h := r.Measure(10, 10)
	assert.Zero(t, w+h)
}
