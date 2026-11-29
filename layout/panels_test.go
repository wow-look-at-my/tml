package layout

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/sema"
	"github.com/wow-look-at-my/tml/style"
	"github.com/wow-look-at-my/tml/widget"
)

// stub is a widget that reports a fixed size, so a placement test is about the placement rather than about measuring.
type stub struct{ w, h int }

func (s stub) Measure(_, _ int) (int, int) { return s.w, s.h }

func (s stub) Draw(cell.Canvas) {}

// wrapper is a composer that keeps a fixed inset, for testing that children are laid out inside what a widget leaves
type wrapper struct {
	stub
	insetW, insetH   int
	free, freeW      bool
	offsetX, offsetY int
}

// Insets splits the inset evenly, and an odd cell goes on the right or the bottom.
func (w wrapper) Insets() sema.Thickness {
	return sema.Thickness{Left: w.insetW / 2, Right: w.insetW - w.insetW/2, Top: w.insetH / 2, Bottom: w.insetH - w.insetH/2}
}

func (w wrapper) Arrange() widget.Layout {
	return widget.Layout{FreeH: w.free, FreeW: w.freeW, OffsetX: w.offsetX, OffsetY: w.offsetY}
}

// dialog is a widget with an opinion about where it belongs.
type dialog struct{ wrapper }

func (d dialog) DefaultAnchor() string { return "center" }

// kept is a widget that asks its canvas to keep it whole on screen.
type kept struct{ stub }

func (kept) Contained() bool { return true }

// A canvas moves a widget that asks for it back inside, and leaves any other child where it was put.
func TestCanvasKeepsAContainedChildOnScreen(t *testing.T) {
	bindings := map[string]widget.Native{"Menu": kept{stub{w: 6, h: 3}}, "Free": stub{w: 6, h: 3}}
	at := func(element, x, y string) Rect {
		root := layoutWith(t, bindings, el("Canvas", nil,
			el(element, map[string]string{"Canvas.x": x, "Canvas.y": y}),
		), 20, 10)
		return child(root, 0).Rect
	}

	assert.Equal(t, Rect{X: 4, Y: 2, W: 6, H: 3}, at("Menu", "4", "2"), "a child that fits stays where it was put")
	assert.Equal(t, Rect{X: 14, Y: 7, W: 6, H: 3}, at("Menu", "18", "9"), "past the far edges it moves back in")
	assert.Equal(t, Rect{X: 0, Y: 0, W: 6, H: 3}, at("Menu", "-3", "-1"))
	assert.Equal(t, Rect{X: 18, Y: 9, W: 6, H: 3}, at("Free", "18", "9"), "a child that did not ask is left alone")
}

// A child placed beside another sits against it: on the right where the canvas has room, else on the left.
func TestCanvasPlacesAChildBesideAnEarlierOne(t *testing.T) {
	bindings := map[string]widget.Native{"Menu": kept{stub{w: 6, h: 4}}, "Sub": kept{stub{w: 8, h: 5}}}
	sub := func(menuX, menuY string, attrs map[string]string) Rect {
		attrs["Canvas.beside"] = "menu"
		root := layoutWith(t, bindings, el("Canvas", nil,
			el("Menu", map[string]string{"id": "menu", "Canvas.x": menuX, "Canvas.y": menuY}),
			el("Sub", attrs),
		), 20, 10)
		return child(root, 1).Rect
	}

	assert.Equal(t, Rect{X: 8, Y: 3, W: 8, H: 5}, sub("2", "1", map[string]string{"Canvas.y": "2"}),
		"against the right edge, and Canvas.y counts from the top of the other")
	assert.Equal(t, Rect{X: 2, Y: 1, W: 8, H: 5}, sub("10", "1", map[string]string{}),
		"with no room on the right it sits against the left edge")
	assert.Equal(t, Rect{X: 9, Y: 1, W: 8, H: 5}, sub("2", "1", map[string]string{"Canvas.x": "1"}),
		"Canvas.x is the gap between the two")
	assert.Equal(t, Rect{X: 1, Y: 1, W: 8, H: 5}, sub("10", "1", map[string]string{"Canvas.x": "1"}),
		"on the left too")
	assert.Equal(t, Rect{X: 8, Y: 5, W: 8, H: 5}, sub("2", "6", map[string]string{"Canvas.y": "3"}),
		"a child that asks to stay whole moves back up")
	assert.Equal(t, Rect{X: 12, Y: 1, W: 8, H: 5}, sub("7", "1", map[string]string{}),
		"with room on neither side it takes the side with more, and is moved back inside")
}

func TestCanvasRejectsAChildBesideNothing(t *testing.T) {
	tests := []struct {
		name    string
		tree    *sema.Node
		wantErr string
	}{
		{"an id no child has", el("Canvas", nil,
			el("Box", map[string]string{"Canvas.beside": "menu"})), `no earlier child of the canvas has the id "menu"`},
		{"a later child", el("Canvas", nil,
			el("Box", map[string]string{"Canvas.beside": "menu"}),
			el("Box", map[string]string{"id": "menu"})), "no earlier child"},
		{"an anchor too", el("Canvas", nil,
			el("Box", map[string]string{"id": "menu"}),
			el("Box", map[string]string{"Canvas.beside": "menu", "Canvas.anchor": "center"})), "write one"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := engine(t).Layout(tc.tree, 20, 10)
			require.ErrorContains(t, err, tc.wantErr)
		})
	}

	// A menu with no parent writes the attribute with no value, and is placed by its coordinates.
	root := layoutTree(t, el("Canvas", nil,
		el("Box", map[string]string{"width": "4", "height": "2", "Canvas.beside": "", "Canvas.x": "3"}),
	), 20, 10)
	assert.Equal(t, Rect{X: 3, Y: 0, W: 4, H: 2}, child(root, 0).Rect)
}

func widgetEngine(t *testing.T, bindings map[string]widget.Native) *Engine {
	t.Helper()
	sheet, err := style.NewSheet(nil, nil)
	require.NoError(t, err)
	registry := widget.NewRegistry()
	for name, native := range bindings {
		registry.Bind(name, native)
	}
	return New(sheet, Options{Widgets: registry})
}

func layoutWith(t *testing.T, bindings map[string]widget.Native, node *sema.Node, w, h int) *Box {
	t.Helper()
	box, err := widgetEngine(t, bindings).Layout(node, w, h)
	require.NoError(t, err)
	return box
}

func child(box *Box, i int) *Box { return box.Children[i] }

func TestCanvasPlacesChildrenAtCoordinates(t *testing.T) {
	root := layoutTree(t, el("Canvas", nil,
		el("Box", map[string]string{"width": "4", "height": "2", "Canvas.x": "3", "Canvas.y": "1"}),
	), 20, 10)

	assert.Equal(t, Rect{X: 3, Y: 1, W: 4, H: 2}, child(root, 0).Rect)
}

// An anchor picks which edges the coordinates are measured from.
func TestCanvasAnchorsToEveryCorner(t *testing.T) {
	tests := []struct {
		anchor string
		want   Rect
	}{
		{"topLeft", Rect{X: 1, Y: 1, W: 4, H: 2}},
		{"topRight", Rect{X: 15, Y: 1, W: 4, H: 2}},
		{"bottomLeft", Rect{X: 1, Y: 7, W: 4, H: 2}},
		{"bottomRight", Rect{X: 15, Y: 7, W: 4, H: 2}},
		{"center", Rect{X: 9, Y: 5, W: 4, H: 2}},
	}
	for _, tc := range tests {
		t.Run(tc.anchor, func(t *testing.T) {
			root := layoutTree(t, el("Canvas", nil,
				el("Box", map[string]string{
					"width": "4", "height": "2",
					"Canvas.x": "1", "Canvas.y": "1", "Canvas.anchor": tc.anchor,
				}),
			), 20, 10)
			assert.Equal(t, tc.want, child(root, 0).Rect)
		})
	}
}

// A canvas takes everything on offer. A single that shrank to its content would leave a child pinned to the bottom-right
func TestCanvasFillsItsSpace(t *testing.T) {
	root := layoutTree(t, el("Canvas", nil, el("Box", map[string]string{"width": "2", "height": "1"})), 20, 10)

	assert.Equal(t, Size{W: 20, H: 10}, root.Content)
}

func TestCanvasChildDefaultsToTheOrigin(t *testing.T) {
	root := layoutTree(t, el("Canvas", nil, el("Box", map[string]string{"width": "4", "height": "2"})), 20, 10)

	assert.Equal(t, Rect{X: 0, Y: 0, W: 4, H: 2}, child(root, 0).Rect)
}

// A dialog says where it belongs, so it lands in the middle without the author positioning it. Saying so explicitly
func TestCanvasAsksTheWidgetWhereItBelongs(t *testing.T) {
	bindings := map[string]widget.Native{"Dialog": dialog{wrapper{stub: stub{w: 4, h: 2}}}}

	centred := layoutWith(t, bindings, el("Canvas", nil, el("Dialog", nil)), 20, 10)
	assert.Equal(t, Rect{X: 8, Y: 4, W: 4, H: 2}, child(centred, 0).Rect)

	pinned := layoutWith(t, bindings, el("Canvas", nil,
		el("Dialog", map[string]string{"Canvas.anchor": "topLeft"}),
	), 20, 10)
	assert.Equal(t, Rect{X: 0, Y: 0, W: 4, H: 2}, child(pinned, 0).Rect)
}

func TestCanvasRejectsNonsensePlacement(t *testing.T) {
	tests := []struct {
		name    string
		attrs   map[string]string
		wantErr string
	}{
		{"unknown anchor", map[string]string{"Canvas.anchor": "middle"}, "expected one of topLeft"},
		{"unknown property", map[string]string{"Canvas.z": "1"}, "takes Canvas.x, Canvas.y, Canvas.anchor and Canvas.beside"},
		{"non-numeric x", map[string]string{"Canvas.x": "left"}, "Canvas.x"},
		{"another panel's property", map[string]string{"Grid.row": "1"}, "only applies to a child of <Grid>"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := engine(t).Layout(el("Canvas", nil, el("Box", tc.attrs)), 20, 10)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

// A composer's children live inside whatever space it kept for itself.
func TestComposerChildrenGoInsideItsInset(t *testing.T) {
	bindings := map[string]widget.Native{"Frame": wrapper{insetW: 4, insetH: 2}}

	// Inside a stack rather than at the root.
	root := layoutWith(t, bindings, el("Stack", nil, el("Frame", nil, text("hello"))), 20, 10)
	frame := child(root, 0)

	assert.Equal(t, Size{W: 9, H: 3}, frame.Content, "five cells of text plus the frame")
	assert.Equal(t, Rect{X: 2, Y: 1, W: 5, H: 1}, child(frame, 0).Rect, "the text starts at the frame's origin, not its corner")
}

func TestUnboundedComposerLetsChildrenOverflow(t *testing.T) {
	bindings := map[string]widget.Native{"Scroller": wrapper{insetW: 1, free: true}}
	tall := el("Stack", nil, text("a"), text("b"), text("c"), text("d"), text("e"))

	root := layoutWith(t, bindings, el("Scroller", nil, tall), 10, 3)

	assert.Equal(t, 3, root.Content.H, "the viewport is the space on offer")
	assert.Equal(t, 5, child(root, 0).Rect.H, "the content keeps its full height")
}

// A control scrolled halfway off the top is clicked where it is drawn.
func TestScrolledComposerShiftsItsChildren(t *testing.T) {
	bindings := map[string]widget.Native{"Scroller": wrapper{free: true, offsetY: 2}}
	tall := el("Stack", nil, text("a"), text("b"), text("c"), text("d"))

	root := layoutWith(t, bindings, el("Scroller", nil, tall), 10, 2)

	assert.Equal(t, -2, child(root, 0).Rect.Y)
}

// Scrolling stops at the content on both axes. The widget draws the last screenful rather than blank space.
func TestAScrolledComposerStopsAtItsContent(t *testing.T) {
	bindings := map[string]widget.Native{
		"Scroller": wrapper{free: true, freeW: true, offsetX: 99, offsetY: 99},
	}
	tall := el("Stack", nil, text("abcdefgh"), text("b"), text("c"), text("d"))

	root := layoutWith(t, bindings, el("Scroller", nil, tall), 3, 2)

	assert.Equal(t, -2, child(root, 0).Rect.Y, "four lines seen through two")
	assert.Equal(t, -5, child(root, 0).Rect.X, "eight cells seen through three")
}
