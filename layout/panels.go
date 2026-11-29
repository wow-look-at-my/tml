// panels.go holds the panels code.

package layout

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/wow-look-at-my/tml/sema"
	"github.com/wow-look-at-my/tml/syntax"
	"github.com/wow-look-at-my/tml/widget"
)

// anchors are the corners a canvas child can be positioned from.
var anchors = []string{"topLeft", "topRight", "bottomLeft", "bottomRight", "center"}

// canvasPlacement is a single child's position on a canvas.
type canvasPlacement struct {
	x, y   int
	anchor string
	// beside is an earlier child this sits against, or nil. The anchor then has no say.
	beside *Box
}

// initCanvas reads every child's placement. A canvas child needs no attributes at all: without them it sits where its
func initCanvas(box *Box) error {
	for i, child := range box.Children {
		place := canvasPlacement{anchor: defaultAnchor(child)}
		anchored := false
		for name, raw := range child.attrs {
			owner, property, dotted := strings.Cut(name, ".")
			if !dotted {
				continue
			}
			if owner != "Canvas" {
				return &syntax.Error{Pos: child.Pos, Message: fmt.Sprintf(
					"attached property %q only applies to a child of <%s>, but this is inside <Canvas>", name, owner)}
			}
			var err error
			switch property {
			case "x":
				place.x, err = strconv.Atoi(raw)
			case "y":
				place.y, err = strconv.Atoi(raw)
			case "anchor":
				if !contains(anchors, raw) {
					err = fmt.Errorf("expected one of %s", strings.Join(anchors, ", "))
				}
				place.anchor = raw
				anchored = true
			case "beside":
				// A level of a cascade writes the attribute with no value when it has no parent.
				if raw != "" {
					place.beside = earlierChild(box.Children[:i], raw)
					if place.beside == nil {
						err = fmt.Errorf("no earlier child of the canvas has the id %q", raw)
					}
				}
			default:
				err = fmt.Errorf("a canvas child takes Canvas.x, Canvas.y, Canvas.anchor and Canvas.beside")
			}
			if err != nil {
				return &syntax.Error{Pos: child.Pos, Message: fmt.Sprintf("%s: %v", name, err)}
			}
		}
		if place.beside != nil && anchored {
			return &syntax.Error{Pos: child.Pos, Message: "Canvas.beside and Canvas.anchor both place the child; write one"}
		}
		child.canvas = place
	}
	return nil
}

// earlierChild is the child with an id among those a canvas places first.
func earlierChild(children []*Box, id string) *Box {
	for _, child := range children {
		if child.ID == id {
			return child
		}
	}
	return nil
}

// besideX is the column of a child w cells wide that sits against the box at: on its right where the canvas has
// room, else. This holds on its left, else on the side with more room. gap is the cells between both.
func besideX(at Rect, w, gap, canvasW int) int {
	right, left := at.X+at.W+gap, at.X-gap-w
	switch {
	case right+w <= canvasW:
		return right
	case left >= 0:
		return left
	case at.X > canvasW-at.X-at.W:
		return left
	}
	return right
}

// defaultAnchor asks a widget where it belongs when nobody said. A dialog answers center.
func defaultAnchor(box *Box) string {
	anchored, ok := box.Native.(widget.Anchored)
	if !ok {
		return "topLeft"
	}
	if anchor := anchored.DefaultAnchor(); contains(anchors, anchor) {
		return anchor
	}
	return "topLeft"
}

// measureFill is what a positioning surface asks for: everything on offer.
func (e *Engine) measureFill(box *Box, inner Constraints) Size {
	for _, child := range box.Children {
		e.measure(child, inner)
	}
	return Size{W: inner.MaxW, H: inner.MaxH}
}

func (e *Engine) arrangeCanvas(box *Box) {
	for _, child := range box.Children {
		w, h := child.desired.W, child.desired.H
		if child.width.Kind == sema.LengthStar {
			w = box.Content.W
		}
		if child.height.Kind == sema.LengthStar {
			h = box.Content.H
		}
		w = min(w, box.Content.W)
		h = min(h, box.Content.H)

		place := child.canvas
		x, y := place.x, place.y
		switch place.anchor {
		case "topRight":
			x = box.Content.W - w - place.x
		case "bottomLeft":
			y = box.Content.H - h - place.y
		case "bottomRight":
			x = box.Content.W - w - place.x
			y = box.Content.H - h - place.y
		case "center":
			x = (box.Content.W-w)/2 + place.x
			y = (box.Content.H-h)/2 + place.y
		}
		if at := place.beside; at != nil {
			x, y = besideX(at.Rect, w, place.x, box.Content.W), at.Rect.Y+place.y
		}
		if kept, ok := child.Native.(widget.Contained); ok && kept.Contained() {
			x = max(0, min(x, box.Content.W-w))
			y = max(0, min(y, box.Content.H-h))
		}
		e.arrange(child, Rect{X: x, Y: y, W: w, H: h})
	}
}

func contains(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}
