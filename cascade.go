// cascade.go holds a menu with submenus: what a host keeps for the <Menu> elements of one open menu.

package tml

import (
	"slices"
	"strconv"
	"strings"

	"github.com/wow-look-at-my/tml/sema"
)

// MenuItem is one choice of a menu. A choice with Items opens a submenu, and its Action is not used.
type MenuItem struct {
	Label  string
	Action string
	Items  []MenuItem
}

// Cascade is an open menu and the submenus open from it. Each of them is one
// <Menu>, which the view repeats over Levels.
type Cascade struct {
	ui *UI
	id string
	// placed says that the root menu is at the cell x, y. Without it the root is in the middle of its canvas.
	placed bool
	x, y   int
	levels []*menuLevel
	// aim is where the pointer last was on a choice whose submenu is open.
	aim menuAim
	// at is the cell the pointer was last on, and pointed says that there was one.
	atX, atY int
	pointed  bool
}

// menuAim is a cell of a menu at a depth.
type menuAim struct {
	set         bool
	depth, x, y int
}

// menuLevel is one open menu of a cascade.
type menuLevel struct {
	title string
	items []MenuItem
	// selected is the marked choice, or negative. Under an open submenu it is the choice that opened it.
	selected int
	// first is the choice on the first row.
	first int
	// shown says that a frame drew this menu, so the geometry the UI holds for its id is its own.
	shown bool
}

// menuBorder is the rows a <Menu> keeps for its border.
const menuBorder = 2

// NewCascade opens a menu in the middle of its canvas. id is the id of the root <Menu>. A submenu takes the id
// that ID reports. ui is the UI of the view that draws the menus.
func NewCascade(ui *UI, id, title string, items []MenuItem) *Cascade {
	return &Cascade{ui: ui, id: id, levels: []*menuLevel{{title: title, items: items, selected: -1}}}
}

// At puts the root menu at a cell of its canvas: under the element that was clicked, or at the pointer.
func (c *Cascade) At(x, y int) *Cascade {
	c.placed, c.x, c.y = true, x, y
	return c
}

// Depth is how many menus are open: the root and its open submenus.
func (c *Cascade) Depth() int { return len(c.levels) }

// ID is the element id of the menu at a depth. The root is at the first depth.
func (c *Cascade) ID(depth int) string {
	if depth == 0 {
		return c.id
	}
	return c.id + "-" + strconv.Itoa(depth)
}

// Owns reports whether an element id is one of the open menus.
func (c *Cascade) Owns(id string) bool { return c.depthOf(id) >= 0 }

// Items is the choices of the menu at a depth.
func (c *Cascade) Items(depth int) []MenuItem { return c.levels[depth].items }

// Selected is the marked choice of the menu at a depth, or negative.
func (c *Cascade) Selected(depth int) int { return c.levels[depth].selected }

// First is the choice on the first row of the menu at a depth.
func (c *Cascade) First(depth int) int { return c.levels[depth].first }

// Levels is the open menus as records, the root first, for an items control over a data template that holds one
// <Menu>. The fields are id, title, items, submenus, selected, first, x, y, anchor and beside.
func (c *Cascade) Levels() sema.Value {
	c.settle()
	records := make([]map[string]sema.Value, len(c.levels))
	for depth, level := range c.levels {
		labels := make([]string, len(level.items))
		var submenus []string
		for i, item := range level.items {
			labels[i] = item.Label
			if len(item.Items) > 0 {
				submenus = append(submenus, strconv.Itoa(i))
			}
		}
		x, y, anchor, beside := c.x, c.y, "center", ""
		if c.placed {
			anchor = "topLeft"
		}
		if depth > 0 {
			// The border of a submenu is one row above the choice that opened it, so its first choice is on that row.
			parent := c.levels[depth-1]
			x, y, beside = 0, parent.selected-parent.first, c.ID(depth-1)
		}
		records[depth] = map[string]sema.Value{
			"id":       sema.StringValue(c.ID(depth)),
			"title":    sema.StringValue(level.title),
			"items":    sema.ListValue(labels),
			"submenus": sema.ListValue(submenus),
			"selected": sema.StringValue(strconv.Itoa(level.selected)),
			"first":    sema.StringValue(strconv.Itoa(level.first)),
			"x":        sema.StringValue(strconv.Itoa(x)),
			"y":        sema.StringValue(strconv.Itoa(y)),
			"anchor":   sema.StringValue(anchor),
			"beside":   sema.StringValue(beside),
		}
		level.shown = true
	}
	return sema.RecordListValue(records)
}

// Hover takes the pointer at a cell of the screen. The choice under it is
// marked, and a choice with a submenu opens it.
func (c *Cascade) Hover(x, y int) bool {
	c.atX, c.atY, c.pointed = x, y, true
	return c.hover(x, y, true)
}

// Rest says that the pointer stopped. The choice under it takes the mark,
// also where Hover left it alone on the way to a submenu.
func (c *Cascade) Rest() bool {
	return c.pointed && c.hover(c.atX, c.atY, false)
}

// Aiming reports whether the last Hover left a choice alone on the way to a submenu, so a Rest can change the menus.
func (c *Cascade) Aiming() bool {
	if !c.pointed {
		return false
	}
	depth, item := c.at(c.atX, c.atY)
	return depth >= 0 && c.towardsSubmenu(depth, item, c.atX, c.atY)
}

func (c *Cascade) hover(x, y int, aim bool) bool {
	before := c.signature()
	depth, item := c.at(x, y)
	switch {
	case depth < 0:
		// The pointer is on no menu. The open menus stay, and the last one loses its mark.
		c.last().selected = -1
		c.aim.set = false
	case aim && c.towardsSubmenu(depth, item, x, y):
	default:
		c.point(depth, item)
		// From a choice whose submenu is open, the next moves can be on the way to that submenu.
		opener := depth < len(c.levels)-1 && item == c.levels[depth].selected
		c.aim = menuAim{set: opener, depth: depth, x: x, y: y}
	}
	return !slices.Equal(before, c.signature())
}

// towardsSubmenu reports whether a cell of the menu at a depth is on the way from the aim to the open submenu of
// that menu. Between the lines from the aim to both near corners of the submenu, with a row to spare.
func (c *Cascade) towardsSubmenu(depth, item, x, y int) bool {
	if !c.aim.set || c.aim.depth != depth || depth >= len(c.levels)-1 || item == c.levels[depth].selected {
		return false
	}
	target, ok := c.ui.Target(c.ID(depth + 1))
	if !ok || !c.levels[depth+1].shown {
		return false
	}
	sub := target.Rect
	// The near edge is the left one of a submenu on the right, and the right one of a submenu on the left.
	edge := sub.X
	if sub.X < c.aim.x {
		edge = sub.X + sub.W - 1
	}
	span, gone := edge-c.aim.x, x-c.aim.x
	if span < 0 {
		span, gone = -span, -gone
	}
	if gone <= 0 || gone >= span {
		return false
	}
	// Each line is at aim.y + gone/span of the way to its corner. The comparison is multiplied by span.
	top := c.aim.y*span + gone*(sub.Y-c.aim.y)
	bottom := c.aim.y*span + gone*(sub.Y+sub.H-1-c.aim.y)
	return y*span >= top-span && y*span <= bottom+span
}

// Activate takes a click the focus ring reported. picked is the choice the user chose: the host runs it and closes
// the menu. A click on a choice with a submenu opens it and picks nothing. taken is false for an event of another
// element.
func (c *Cascade) Activate(event Event) (picked *MenuItem, taken bool) {
	depth := c.depthOf(event.ID)
	if depth < 0 {
		return nil, false
	}
	level := c.levels[depth]
	item := partItem(event.Part)
	if !level.shown || item < 0 || item >= len(level.items) {
		return nil, true
	}
	if len(level.items[item].Items) > 0 {
		c.point(depth, item)
		return nil, true
	}
	return &level.items[item], true
}

// Key takes a key, by the name of its stroke. The arrows move the mark through the last open menu. Right, enter
// and space open a submenu, and left closes one. Enter and space on any other choice pick it. taken is false for
// a key the menus have no use for, and for enter and space when no choice is marked.
func (c *Cascade) Key(stroke string) (picked *MenuItem, taken bool) {
	level := c.last()
	switch stroke {
	case "up", "k", "shift+tab":
		c.step(-1)
	case "down", "j", "tab":
		c.step(1)
	case "left", "h":
		if len(c.levels) > 1 {
			c.levels = c.levels[:len(c.levels)-1]
		}
	case "right", "l", "enter", "space":
		pick := stroke == "enter" || stroke == "space"
		if level.selected < 0 || level.selected >= len(level.items) {
			// Enter with no mark picks nothing, and the host decides what that does.
			return nil, !pick
		}
		item := &level.items[level.selected]
		if len(item.Items) > 0 {
			c.levels = append(c.levels, &menuLevel{items: item.Items})
		} else if pick {
			return item, true
		}
	default:
		return nil, false
	}
	return nil, true
}

// Scroll takes a wheel turn the focus ring reported over a menu with more choices than rows. It reports whether
// the menu moved.
func (c *Cascade) Scroll(event Event) bool {
	depth := c.depthOf(event.ID)
	if depth < 0 || event.Kind != Scrolled {
		return false
	}
	level := c.levels[depth]
	first := max(0, min(level.first+event.Delta, len(level.items)-c.rows(depth)))
	if first == level.first {
		return false
	}
	// The choices move under the pointer, so another is under it now. The frame on screen still has the one.
	under := -1
	if at, item := c.at(c.atX, c.atY); c.pointed && at == depth && item >= 0 {
		under = item + first - level.first
	}
	// A submenu is against the row of the choice that opened it, and that row moves.
	level.first, c.levels = first, c.levels[:depth+1]
	if under >= 0 {
		c.point(depth, under)
	}
	c.aim.set = false
	return true
}

func (c *Cascade) last() *menuLevel { return c.levels[len(c.levels)-1] }

func (c *Cascade) depthOf(id string) int {
	for depth := range c.levels {
		if c.ID(depth) == id {
			return depth
		}
	}
	return -1
}

// rows is how many choices the menu at a depth shows. A menu no frame drew yet shows all of them.
func (c *Cascade) rows(depth int) int {
	level := c.levels[depth]
	target, ok := c.ui.Target(c.ID(depth))
	if !ok || !level.shown {
		return len(level.items)
	}
	return max(0, min(len(level.items), target.Box.H-menuBorder))
}

// settle holds each first to the last run that fills its box, as the <Menu> does when it draws.
func (c *Cascade) settle() {
	for depth, level := range c.levels {
		level.first = max(0, min(level.first, len(level.items)-c.rows(depth)))
	}
}

// at is the menu under a cell of the screen and the choice there. The depth is negative for a cell on no menu, and
// the choice for a border. A submenu covers the menu under it.
func (c *Cascade) at(x, y int) (depth, item int) {
	for depth := len(c.levels) - 1; depth >= 0; depth-- {
		target, ok := c.ui.Target(c.ID(depth))
		if !ok || !c.levels[depth].shown {
			continue
		}
		r := target.Rect
		if x < r.X || x >= r.X+r.W || y < r.Y || y >= r.Y+r.H {
			continue
		}
		if target.Part == nil {
			return depth, -1
		}
		return depth, partItem(target.Part.Part(x-target.Box.X, y-target.Box.Y))
	}
	return -1, -1
}

// point puts the pointer on a choice of the menu at a depth.
func (c *Cascade) point(depth, item int) {
	level := c.levels[depth]
	deepest := depth == len(c.levels)-1
	if item < 0 || item >= len(level.items) {
		// A border is no choice. The mark stays on a choice whose submenu is open.
		if deepest {
			level.selected = -1
		}
		return
	}
	if item == level.selected && !deepest {
		// The pointer is back on the choice whose submenu is open. That submenu stays, with no mark.
		c.levels = c.levels[:depth+2]
		c.last().selected = -1
		return
	}
	c.levels = c.levels[:depth+1]
	level.selected = item
	if sub := level.items[item].Items; len(sub) > 0 {
		c.levels = append(c.levels, &menuLevel{items: sub, selected: -1})
	}
}

// step moves the mark of the last menu, around its ends, and keeps it in view.
func (c *Cascade) step(by int) {
	depth := len(c.levels) - 1
	level, n := c.levels[depth], len(c.levels[depth].items)
	if n == 0 {
		return
	}
	switch {
	case level.selected < 0 && by > 0:
		level.selected = 0
	case level.selected < 0:
		level.selected = n - 1
	default:
		level.selected = (level.selected + by + n) % n
	}
	rows := c.rows(depth)
	level.first = max(level.selected-rows+1, min(level.first, level.selected))
}

// signature is everything the menus draw from that the pointer can change.
func (c *Cascade) signature() []int {
	sig := make([]int, 0, 2*len(c.levels))
	for _, level := range c.levels {
		sig = append(sig, level.selected, level.first)
	}
	return sig
}

// partItem reads the choice out of the part name a <Menu> gives a row, or is negative.
func partItem(part string) int {
	raw, ok := strings.CutPrefix(part, "item:")
	if !ok {
		return -1
	}
	item, err := strconv.Atoi(raw)
	if err != nil {
		return -1
	}
	return item
}
