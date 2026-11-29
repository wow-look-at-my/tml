// menu.go holds the menu: a framed column of choices, opened at a place on a canvas.

package widgets

import (
	"strconv"

	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/widget"
)

var menuAttrs = []string{"items", "title", "selected", "first", "maxWidth", "color", "accent", "accentText"}

// menuMaxWidth is how wide a menu gets when the element sets no maxWidth.
const menuMaxWidth = 40

// menuChrome is the cells a menu keeps beside each choice: the border and one cell of padding, on both sides.
const menuChrome = 4

// menu is a framed column of choices. It is as wide as its longest line, up
// to a cap, and a longer choice is cut. A canvas keeps it whole on screen.
type menu struct {
	items    []string
	title    string
	selected int
	// first is the choice on the first row, which the host owns.
	first int
	// rows is how many choices the box had room for when it was last drawn.
	rows               int
	maxWidth           int
	color              cell.Color
	accent, accentText cell.Color
	measure            widget.Measurer
}

func newMenu(ctx widget.Context) (widget.Native, error) {
	m := &menu{items: ctx.Attrs.List("items"), title: ctx.Attrs.String("title", ""), measure: ctx.Measure}
	m.rows = len(m.items)
	var err error
	if m.selected, err = ctx.Attrs.Int("selected", -1); err != nil {
		return nil, err
	}
	if m.first, err = ctx.Attrs.Int("first", 0); err != nil {
		return nil, err
	}
	if m.maxWidth, err = ctx.Attrs.Int("maxWidth", menuMaxWidth); err != nil {
		return nil, err
	}
	if m.maxWidth <= menuChrome {
		return nil, ctx.Attrs.Errorf("maxWidth", "a menu needs more than %d cells, got %d", menuChrome, m.maxWidth)
	}
	if m.color, err = ctx.Color("color"); err != nil {
		return nil, err
	}
	if m.accent, err = ctx.Color("accent"); err != nil {
		return nil, err
	}
	if m.accentText, err = ctx.Color("accentText"); err != nil {
		return nil, err
	}
	return m, nil
}

// Contained keeps the menu whole on its canvas: opened near an edge, it moves back inside.
func (m *menu) Contained() bool { return true }

// Part names the choice on row y as "item:N". This happens where N counts
// from the first choice of the menu and not from the first one shown.
func (m *menu) Part(_, y int) string {
	if y < 1 || y > m.rows {
		return ""
	}
	return "item:" + strconv.Itoa(m.top()+y-1)
}

// top is the choice on the first row: first, held to the last run that fills the box.
func (m *menu) top() int {
	return max(0, min(m.first, len(m.items)-m.rows))
}

// Measure is the longest line with its chrome, held to the cap and to the room on offer.
func (m *menu) Measure(maxW, maxH int) (int, int) {
	width := menuChrome
	if m.title != "" {
		width = m.measure.Width(m.title) + menuChrome
	}
	for _, item := range m.items {
		width = max(width, m.measure.Width(item)+menuChrome)
	}
	width = min(width, m.maxWidth)
	if maxW > 0 {
		width = min(width, maxW)
	}
	height := len(m.items) + 2
	if maxH > 0 {
		height = min(height, maxH)
	}
	return width, height
}

func (m *menu) Draw(c cell.Canvas) {
	w, h := c.Size()
	border, _ := cell.BorderNamed("rounded")
	c.Box(0, 0, w, h, border, paint(m.color))
	edgeTitle(c, m.measure, m.title, "left", w)
	m.rows = max(0, min(len(m.items), h-2))
	top := m.top()
	for row := range m.rows {
		i := top + row
		var style cell.Style
		if i == m.selected {
			style = m.marked()
		}
		// The mark covers the row from border to border.
		c.Fill(1, 1+row, w-2, 1, style)
		c.Line(2, 1+row, m.measure.Text(m.items[i], cell.Style{}).Truncate(max(0, w-menuChrome), "…"), style)
	}
	// An arrow on the border says that choices are cut off on that side.
	if w > menuChrome && top > 0 {
		c.Text(w-3, 0, "▲", cell.Style{})
	}
	if w > menuChrome && top+m.rows < len(m.items) {
		c.Text(w-3, h-1, "▼", cell.Style{})
	}
}

// marked is the look of the selected choice: the accent colours when the element gave any, else reversed.
func (m *menu) marked() cell.Style {
	if m.accent == (cell.Color{}) && m.accentText == (cell.Color{}) {
		return cell.Style{}.Reverse(true)
	}
	return cell.Style{Fg: m.accentText, Bg: m.accent}
}
