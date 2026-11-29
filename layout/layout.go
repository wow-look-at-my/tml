// Package layout turns an expanded TML tree into sized, positioned boxes. A pair of passes, as in XAML: measure asks every
package layout

import (
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/wow-look-at-my/go-containers/set"

	"github.com/wow-look-at-my/tml/sema"
	"github.com/wow-look-at-my/tml/style"
	"github.com/wow-look-at-my/tml/syntax"
	"github.com/wow-look-at-my/tml/widget"
)

// Size is a measurement in terminal cells.
type Size struct{ W, H int }

// Rect is a position and size relative to the parent's content origin.
type Rect struct{ X, Y, W, H int }

// Constraints is the space available to a node.
type Constraints struct{ MaxW, MaxH int }

// Overflow is what a Text does with a line wider than the space it is given.
type Overflow string

const (
	// OverflowWrap continues the line on the next row. It is the default.
	OverflowWrap Overflow = "wrap"
	// OverflowClip cuts the line at the edge.
	OverflowClip Overflow = "clip"
	// OverflowEllipsis cuts it earlier and marks the cut.
	OverflowEllipsis Overflow = "ellipsis"
	// OverflowPath cuts a path in its middle: the start and the last element stay, and a mark replaces the rest.
	OverflowPath Overflow = "path"
)

// singleLine reports whether the overflow keeps each line on its own row.
func (o Overflow) singleLine() bool {
	return o == OverflowClip || o == OverflowEllipsis || o == OverflowPath
}

// Visibility is what an element does with the slot layout would give it, spelled by the `state` attribute.
type Visibility uint8

const (
	// Visible takes its slot and draws into it.
	Visible Visibility = iota
	// Hidden keeps its slot and draws nothing, so the row it sits in stays the size it was.
	Hidden
	// Collapsed gives its slot back: the layout closes up as if the element were never written.
	Collapsed
)

// stateAttr is the attribute that carries a Visibility.
const stateAttr = "state"

// Box is a laid-out node.
type Box struct {
	Name string
	// Rect is the box's outer rect, margin included, relative to the parent's content origin.
	Rect Rect
	// Screen is the same box in viewport coordinates, with margin excluded so it covers the cells the box
	Screen Rect
	// Clip is the region an ancestor still shows. It is the viewport for anything outside a Scrollbox, and the visible
	Clip Rect
	// Content is the size available inside margin, border and padding. It is what a bound widget is told to render into.
	Content Size
	Style   style.Resolved
	Text    string
	// Visibility is what this element does with its slot: drawn, kept blank, or given back. It is the `state` attribute.
	Visibility Visibility
	// Overflow is what a Text does with more text than its width holds; empty on every other element.
	Overflow Overflow
	// Native is the widget behind this element, if any. Layout measures it and the renderer asks it to draw; TML never
	Native   widget.Native
	Children []*Box
	Pos      syntax.Pos

	// ID and Action identify an interactive element to the host: ID names it, Action is what it reports when activated.
	ID     string
	Action string
	// Tooltip is the text shown beside the pointer when it rests on the element.
	Tooltip string
	// State is how this element renders in this frame -- focused, hovered, held.
	State widget.State

	// focus reports whether the keyboard can land here. An element with an id but no focus still answers the pointer.
	focus bool
	// tracked reports whether the pointer reaches this element: it takes focus, or it has an id or a tooltip.
	tracked bool
	attrs   map[string]string
	slot    string
	desired Size
	// offered is the space the box was last measured against. Arrange measures again when it gives a different width.
	offered Constraints
	width   sema.Length
	height  sema.Length

	// Grid state: the track definitions, the sizes auto tracks measured, and this box's own placement within its parent
	cols, rows              []track
	autoWidths, autoHeights []int
	collapse                []int
	place                   placement

	// canvas is this box's placement within a parent Canvas; scroll is where a scrolling region's content ended up.
	canvas canvasPlacement
	scroll Scroll
}

// Options configure an engine.
type Options struct {
	// Widgets resolves element names to widgets.
	Widgets *widget.Registry
	// FS is the filesystem the view was loaded from, handed to any widget that reads a file.
	FS fs.FS
	// Dark reports whether the view renders against a dark theme.
	Dark bool
	// Interaction carries focus and pointer state across frames. A nil value means nothing is focusable.
	Interaction Interaction
	// Measure is how wide a grapheme cluster is, in cells. Nil is the Unicode default. See widget.Measurer.
	Measure widget.Measurer
	// Override supplies attributes that replace what the document wrote, for the element carrying the given id.
	Override func(id string) map[string]string
}

// Engine lays out expanded trees against a stylesheet.
type Engine struct {
	sheet *style.Sheet
	opts  Options
	// phase is the animation step, and animating is whether the last layout put one on screen.
	phase     int
	animating bool
}

// New returns an engine that resolves named styles through sheet and widgets through opts.
func New(sheet *style.Sheet, opts Options) *Engine {
	return &Engine{sheet: sheet, opts: opts}
}

// SetOverride installs the per-element attribute override. An inspector calls it as soon as when it attaches; passing nil
func (e *Engine) SetOverride(fn func(id string) map[string]string) { e.opts.Override = fn }

// Advance moves every animation on to its next frame. Nothing changes on screen until the next layout.
func (e *Engine) Advance() { e.phase++ }

// Animating reports whether the last layout left something animating on screen.
func (e *Engine) Animating() bool { return e.animating }

// layoutAttrs are consumed by the engine; every other attribute is styling, unless a widget claims it. Attached
var layoutAttrs = set.Of(
	"width", "height", "orientation", "gap", "style", "overflow",
	"columns", "rows", "collapse", "id", "action", "tooltip",
	"offset", "offsetX", "scrollbar",
	"title", "titleAlign",
	stateAttr,
)

func isLayoutAttr(name string) bool {
	return layoutAttrs.Contains(name) || strings.Contains(name, ".")
}

// Layout measures and arranges the tree inside a viewport.
func (e *Engine) Layout(node *sema.Node, width, height int) (*Box, error) {
	return e.layout(node, width, height, fitNone)
}

// Fit lays the tree out at the given width, as tall as its content asks, up
// to maxHeight.
func (e *Engine) Fit(node *sema.Node, width, maxHeight int) (*Box, error) {
	return e.layout(node, width, maxHeight, fitHeight)
}

// Shrink lays the tree out as wide and as tall as its content asks, up to
// width and maxHeight.
func (e *Engine) Shrink(node *sema.Node, width, maxHeight int) (*Box, error) {
	return e.layout(node, width, maxHeight, fitBoth)
}

// fitMode is which axes of the root take the content's size rather than the viewport's.
type fitMode int

const (
	fitNone fitMode = iota
	fitHeight
	fitBoth
)

// Height is how many rows node takes at width, however tall that is.
func (e *Engine) Height(node *sema.Node, width int) (int, error) {
	p := &pass{e: e}
	box, err := p.build(node)
	if err != nil {
		return 0, err
	}
	// A MaxH of zero is no bound, which is what a scrolling region measures its children against.
	return e.measure(box, Constraints{MaxW: width}).H, nil
}

func (e *Engine) layout(node *sema.Node, width, height int, mode fitMode) (*Box, error) {
	fit := mode != fitNone
	p := &pass{e: e, paints: true}
	// A layout answers for the tree in front of it, so the last frame's answer must not outlive it.
	e.animating = false
	box, err := p.build(node)
	if err != nil {
		return nil, err
	}
	p.syncState(box)

	e.measure(box, Constraints{MaxW: width, MaxH: height})

	// The root fills the viewport unless it asked for a specific size. Filling is what a view wants by default.
	rect := Rect{W: width, H: height}
	if box.width.Kind == sema.LengthCells || mode == fitBoth {
		rect.W = min(box.desired.W, width)
	}
	if box.height.Kind == sema.LengthCells || fit {
		rect.H = min(box.desired.H, height)
	}
	e.arrange(box, rect)
	viewport := Rect{W: width, H: height}
	if fit {
		viewport.H = rect.H
	}
	if mode == fitBoth {
		viewport.W = rect.W
	}
	setScreen(box, 0, 0, viewport)
	p.publish()
	return box, nil
}

func (p *pass) build(node *sema.Node) (*Box, error) {
	e := p.e
	if node.Kind == syntax.TextNode {
		return &Box{Name: "#text", Text: node.Text, Pos: node.Pos, attrs: map[string]string{}}, nil
	}

	// A node carrying a component's name is never a widget, however the component happens to be called.
	factory, hasFactory := e.opts.Widgets.Factory(node.Name)
	hasFactory = hasFactory && !node.Component
	claimed := set.New[string]()
	if hasFactory {
		claimed.AddRange(factory.Attributes()...)
	}

	attrs := make(map[string]string, len(node.Attrs))
	for name, value := range node.Attrs {
		attrs[name] = value.String()
	}
	// An override replaces what the document said, for a single element, until the host drops it. It lands before anything
	if e.opts.Override != nil {
		for name, value := range e.opts.Override(attrs["id"]) {
			attrs[name] = value
		}
	}
	inline := map[string]string{}
	for name, value := range attrs {
		if !isLayoutAttr(name) && !claimed.Contains(name) {
			inline[name] = value
		}
	}
	resolved, err := e.sheet.Resolve(attrs["style"], inline)
	if err != nil {
		return nil, &syntax.Error{Pos: node.Pos, Message: fmt.Sprintf("<%s>: %v", node.Name, err)}
	}

	box := &Box{
		Name:    node.Name,
		Style:   resolved,
		Pos:     node.Pos,
		attrs:   attrs,
		slot:    node.Slot,
		ID:      attrs["id"],
		Action:  attrs["action"],
		Tooltip: attrs["tooltip"],
	}
	if box.Visibility, err = visibilityAttr(node, attrs); err != nil {
		return nil, err
	}
	if box.width, err = lengthAttr(node, attrs, "width"); err != nil {
		return nil, err
	}
	if box.height, err = lengthAttr(node, attrs, "height"); err != nil {
		return nil, err
	}

	// Text collapses its character data into a single string; every other element keeps its children as boxes.
	if node.Name == "Text" {
		box.Text = textOf(node)
		if box.Overflow, err = overflowAttr(node, attrs); err != nil {
			return nil, err
		}
		return box, nil
	}
	if native, ok := e.opts.Widgets.Lookup(node.Name); ok && !node.Component {
		box.Native = native
	} else if hasFactory {
		native, err := factory.Build(widget.Context{
			Attrs:   widget.NewAttrs(node.Name, node.Attrs, node.Order),
			FS:      e.opts.FS,
			Dir:     path.Dir(node.Pos.File),
			Dark:    e.opts.Dark,
			Theme:   e.sheet.Palette(),
			Measure: e.opts.Measure,
			Frame:   e.phase,
			Styles:  e.sheet.Paint,
		})
		if err != nil {
			return nil, &syntax.Error{Pos: node.Pos, Message: err.Error()}
		}
		box.Native = native
	}
	if box.Native == nil && box.Tooltip != "" {
		// The pointer reaches a widget only, so a tooltip anywhere else would never show.
		return nil, &syntax.Error{Pos: node.Pos, Message: fmt.Sprintf(
			"<%s> has a tooltip, and only a widget answers the pointer; put the tooltip on the widget around it", node.Name)}
	}
	if box.Native != nil {
		// An animating widget in a painted frame is the whole answer to "does the host still have to paint".
		if animator, ok := box.Native.(widget.Animator); ok && p.paints && box.Visibility == Visible && animator.Animating() {
			e.animating = true
		}
		// A widget nothing drew takes no input: the pointer cannot land on a slot that was kept blank or given back.
		if box.Visibility == Visible {
			if err := p.track(box); err != nil {
				return nil, err
			}
		}
		// A composer keeps its children: they are laid out inside whatever space it insets for itself, and handed back to it
		if _, wraps := box.Native.(widget.Composer); !wraps {
			return box, nil
		}
		if templated, ok := box.Native.(widget.Templated); ok {
			chrome, err := p.buildTemplate(node, templated)
			if err != nil {
				return nil, err
			}
			box.Children = []*Box{chrome}
			return box, rejectAttachedProperties(box)
		}
	}
	for _, child := range node.Children {
		built, err := p.build(child)
		if err != nil {
			return nil, err
		}
		box.Children = append(box.Children, built)
	}

	switch box.Name {
	case "Grid":
		if err := initGrid(box); err != nil {
			return nil, err
		}
	case "Canvas":
		if err := initCanvas(box); err != nil {
			return nil, err
		}
	default:
		if err := rejectAttachedProperties(box); err != nil {
			return nil, err
		}
	}
	return box, nil
}

// rejectAttachedProperties catches Grid.row and friends written on a child of something that is not a Grid. Ignoring
func rejectAttachedProperties(box *Box) error {
	for _, child := range box.Children {
		for name := range child.attrs {
			owner, _, dotted := strings.Cut(name, ".")
			if !dotted {
				continue
			}
			return &syntax.Error{Pos: child.Pos, Message: fmt.Sprintf(
				"attached property %q only applies to a child of <%s>, but this is inside <%s>", name, owner, box.Name)}
		}
	}
	return nil
}

func textOf(node *sema.Node) string {
	var b strings.Builder
	for _, child := range node.Children {
		if child.Kind == syntax.TextNode {
			b.WriteString(child.Text)
		}
	}
	return b.String()
}

// overflowAttr reads what a Text does with more text than its width holds. Wrapping is the default, because that loses
// nothing. A line the reader scans rather than reads -- a log tail in a card -- says clip instead. The box is then as
// tall as the text has lines, however narrow it gets.
func overflowAttr(node *sema.Node, attrs map[string]string) (Overflow, error) {
	raw, ok := attrs["overflow"]
	if !ok {
		value, present := node.Attr("overflow")
		if !present {
			return OverflowWrap, nil
		}
		raw = value.String()
	}
	switch Overflow(raw) {
	case OverflowWrap, OverflowClip, OverflowEllipsis, OverflowPath:
		return Overflow(raw), nil
	default:
		return "", &syntax.Error{Pos: node.Pos, Message: fmt.Sprintf(
			"<Text> overflow: %q is not wrap, clip, ellipsis or path", raw)}
	}
}

// visibilityAttr reads what the element does with its slot. An element that writes no state is visible. A state that is
// not one of the names is refused by name, rather than guessed at.
func visibilityAttr(node *sema.Node, attrs map[string]string) (Visibility, error) {
	raw, ok := attrs[stateAttr]
	if !ok {
		return Visible, nil
	}
	switch raw {
	case "visible":
		return Visible, nil
	case "hidden":
		return Hidden, nil
	case "collapsed":
		return Collapsed, nil
	default:
		return Visible, &syntax.Error{Pos: node.Pos, Message: fmt.Sprintf(
			"<%s> state: %q is not visible, hidden or collapsed", node.Name, raw)}
	}
}

// lengthAttr reads a size off the node, or off the merged attributes when an override supplied a size. The override wins,
func lengthAttr(node *sema.Node, attrs map[string]string, name string) (sema.Length, error) {
	raw, overridden := attrs[name]
	value, ok := node.Attr(name)
	switch {
	case !ok && !overridden:
		return sema.Length{Kind: sema.LengthAuto}, nil
	case ok && !overridden:
		if value.Type().Kind == sema.KindLength {
			return value.Length(), nil
		}
		raw = value.String()
	}
	length, err := sema.ParseLength(raw)
	if err != nil {
		return sema.Length{}, &syntax.Error{Pos: node.Pos, Message: fmt.Sprintf("<%s> %s: %v", node.Name, name, err)}
	}
	return length, nil
}

// outer is the space a box consumes beyond its content: margin, border and padding.
func (b *Box) outer() (w, h int) {
	frameW, frameH := b.Style.Frame()
	return frameW + b.Style.Margin.Horizontal(), frameH + b.Style.Margin.Vertical()
}

// Vertical reports the stack direction. Vertical is the default because a column is the common case in a terminal.
func (b *Box) Vertical() bool {
	if value, ok := b.attrs["orientation"]; ok {
		return value != "horizontal"
	}
	return true
}

// Gap is the blank run between stacked children.
func (b *Box) Gap() int { return b.gap() }

func (b *Box) vertical() bool { return b.Vertical() }

func (b *Box) gap() int {
	value, ok := b.attrs["gap"]
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
