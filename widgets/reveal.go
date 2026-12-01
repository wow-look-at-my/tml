// reveal.go holds reveal.

package widgets

import (
	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/sema"
	"github.com/wow-look-at-my/tml/widget"
)

var revealAttrs = []string{"on"}

// reveal draws its content only while the pointer is on it, or on the element
// around it. Otherwise its cells are blank.
type reveal struct {
	// on makes the content wait for the pointer. Off, the content always shows.
	on    bool
	state widget.State
}

func (r *reveal) SetState(state widget.State) { r.state = state }

func newReveal(ctx widget.Context) (widget.Native, error) {
	on, err := ctx.Attrs.Bool("on", true)
	if err != nil {
		return nil, err
	}
	return &reveal{on: on}, nil
}

// Insets is nothing: a reveal takes no cell of its own.
func (r *reveal) Insets() sema.Thickness { return sema.Thickness{} }

// Measure is only reached when the element is empty, and an empty reveal is no cells.
func (r *reveal) Measure(_, _ int) (int, int) { return 0, 0 }

// Draw paints nothing behind the content.
func (r *reveal) Draw(cell.Canvas) {}

// Overlay blanks what the children drew back to the fill behind them, unless the pointer is on the element.
func (r *reveal) Overlay(c cell.Canvas) {
	if !r.on || r.state.Hovered {
		return
	}
	w, h := c.Size()
	c.Erase(0, 0, w, h)
}
