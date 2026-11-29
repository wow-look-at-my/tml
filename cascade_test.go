package tml_test

import _ "embed"

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml"
	"github.com/wow-look-at-my/tml/input"
)

// cascadeView is a canvas that draws each open menu of a cascade.
//
//go:embed testdata/cascade-view.xml
var cascadeView string

// cascadeItems is a menu with a submenu in a submenu.
func cascadeItems() []tml.MenuItem {
	return []tml.MenuItem{
		{Label: "Window", Items: []tml.MenuItem{
			{Label: "New window", Action: "new-window"},
			{Label: "Close", Action: "close-window"},
		}},
		{Label: "Pane", Items: []tml.MenuItem{
			{Label: "Split right", Action: "split"},
			{Label: "Zoom", Items: []tml.MenuItem{{Label: "In", Action: "zoom-in"}, {Label: "Out", Action: "zoom-out"}}},
		}},
		{Label: "Keys", Action: "keys"},
	}
}

// cascadeRig is a cascade on a view with no terminal.
type cascadeRig struct {
	t             *testing.T
	view          *tml.View
	menu          *tml.Cascade
	width, height int
}

func newCascadeRig(t *testing.T, width, height, x, y int, items []tml.MenuItem) *cascadeRig {
	t.Helper()
	loaded, err := view(t, cascadeView, tml.Options{})
	require.NoError(t, err)
	r := &cascadeRig{t: t, view: loaded, width: width, height: height}
	r.menu = tml.NewCascade(loaded.UI(), "menu", "app", items).At(x, y)
	r.lines()
	return r
}

// lines draws a frame, which also publishes where each menu is.
func (r *cascadeRig) lines() []string {
	r.t.Helper()
	frame, err := r.view.Draw(tml.Props{"menus": r.menu.Levels()}, r.width, r.height)
	require.NoError(r.t, err)
	lines := frame.Lines()
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return lines
}

// cell is a cell of a choice of the menu at a depth.
func (r *cascadeRig) cell(depth, item int) (x, y int) {
	r.t.Helper()
	target, ok := r.view.UI().Target(r.menu.ID(depth))
	require.True(r.t, ok, "no menu at depth %d on screen", depth)
	return target.Rect.X + 2, target.Rect.Y + 1 + item
}

// hover puts the pointer on a choice, and draws the frame that follows.
func (r *cascadeRig) hover(depth, item int) bool {
	r.t.Helper()
	x, y := r.cell(depth, item)
	changed := r.menu.Hover(x, y)
	r.lines()
	return changed
}

// click presses and releases on a choice, as a program routes it: the pointer first, then the event of the ring.
func (r *cascadeRig) click(depth, item int) *tml.MenuItem {
	r.t.Helper()
	x, y := r.cell(depth, item)
	var picked *tml.MenuItem
	for _, action := range []input.Action{input.Press, input.Release} {
		r.menu.Hover(x, y)
		for _, event := range r.view.UI().Update(input.Mouse{X: x, Y: y, Button: input.ButtonLeft, Action: action}) {
			if event.Kind == tml.Activated {
				item, taken := r.menu.Activate(event)
				require.True(r.t, taken)
				picked = item
			}
		}
		r.lines()
	}
	return picked
}

func (r *cascadeRig) labels(depth int) []string {
	var labels []string
	for _, item := range r.menu.Items(depth) {
		labels = append(labels, item.Label)
	}
	return labels
}

func TestACascadeOpensASubmenuBesideTheChoiceThePointerIsOn(t *testing.T) {
	r := newCascadeRig(t, 40, 8, 1, 0, cascadeItems())
	assert.Equal(t, []string{
		" ╭ app ─────╮",
		" │ Window > │",
		" │ Pane   > │",
		" │ Keys     │",
		" ╰──────────╯",
	}, r.lines()[:5], "a choice with a submenu shows the mark")

	assert.True(t, r.hover(0, 1), "the pointer on a choice changes what the menus draw")
	assert.Equal(t, []string{
		" ╭ app ─────╮",
		" │ Window > │╭───────────────╮",
		" │ Pane   > ││ Split right   │",
		" │ Keys     ││ Zoom        > │",
		" ╰──────────╯╰───────────────╯",
	}, r.lines()[:5], "the first choice of the submenu is on the row of the choice that opened it")
	assert.Equal(t, 2, r.menu.Depth())
	assert.Equal(t, 1, r.menu.Selected(0))
	assert.Equal(t, -1, r.menu.Selected(1), "the pointer marks nothing in a submenu it is not on")
	assert.False(t, r.hover(0, 1), "a move inside one choice changes nothing")

	// In the submenu, the choice that opened it stays marked.
	r.hover(1, 1)
	assert.Equal(t, 3, r.menu.Depth(), "a submenu opens its own")
	assert.Equal(t, []int{1, 1, -1}, []int{r.menu.Selected(0), r.menu.Selected(1), r.menu.Selected(2)})
	assert.Equal(t, []string{"In", "Out"}, r.labels(2))
	assert.Contains(t, r.lines()[2], "│ Split right   │╭─────╮")
	assert.Contains(t, r.lines()[3], "│ Zoom        > ││ In  │")

	// Back on the first menu, another choice closes what the last one opened.
	r.hover(0, 0)
	assert.Equal(t, 2, r.menu.Depth())
	assert.Equal(t, []string{"New window", "Close"}, r.labels(1))
	r.hover(0, 2)
	assert.Equal(t, 1, r.menu.Depth(), "a choice with no submenu opens none")

	// Off the menus, an open submenu stays and the last menu loses its mark.
	r.hover(0, 1)
	r.hover(1, 0)
	assert.True(t, r.menu.Hover(39, 7))
	assert.Equal(t, 2, r.menu.Depth())
	assert.Equal(t, []int{1, -1}, []int{r.menu.Selected(0), r.menu.Selected(1)})
}

// aimItems is a menu whose first choice opens a submenu that reaches under the other choices.
func aimItems() []tml.MenuItem {
	var sub []tml.MenuItem
	for _, label := range strings.Split("a,b,c,d,e,f", ",") {
		sub = append(sub, tml.MenuItem{Label: label, Action: label})
	}
	items := []tml.MenuItem{{Label: "Tools", Items: sub}}
	for _, label := range strings.Split("x1,x2,x3,x4", ",") {
		items = append(items, tml.MenuItem{Label: label, Action: label})
	}
	return items
}

// A pointer that goes from a choice down into its submenu crosses the choices under that choice. A menu that
// marked each of them would close the submenu on the way to it.
func TestACascadeKeepsASubmenuOpenWhileThePointerGoesTowardsIt(t *testing.T) {
	r := newCascadeRig(t, 40, 10, 0, 0, aimItems())
	// to moves the pointer to a cell, and draws the frame that follows.
	to := func(x, y int) bool {
		changed := r.menu.Hover(x, y)
		r.lines()
		return changed
	}
	open := func() {
		t.Helper()
		to(2, 1)
		require.Equal(t, 2, r.menu.Depth(), "the pointer on the first choice opens its submenu")
		require.Equal(t, "│ Tools > ││ a │", r.lines()[1], "the submenu starts at column 11")
	}

	// One row down and towards the submenu is on the way to it.
	open()
	assert.False(t, to(5, 2), "the choice on the way takes no mark")
	assert.Equal(t, 2, r.menu.Depth())
	assert.Equal(t, 0, r.menu.Selected(0))
	assert.True(t, r.menu.Aiming())

	// The pointer that stops there means that choice.
	assert.True(t, r.menu.Rest())
	assert.Equal(t, 1, r.menu.Selected(0))
	assert.Equal(t, 1, r.menu.Depth(), "a choice with no submenu closes the one that was open")
	assert.False(t, r.menu.Aiming())
	assert.False(t, r.menu.Rest(), "a second rest changes nothing")

	// Straight down is not towards the submenu.
	open()
	assert.True(t, to(2, 3))
	assert.Equal(t, 2, r.menu.Selected(0))
	assert.Equal(t, 1, r.menu.Depth())

	// Far down is on the way while the pointer is near the submenu, and not while it is near where it started.
	open()
	assert.False(t, to(8, 5))
	assert.True(t, to(4, 5))
	assert.Equal(t, 4, r.menu.Selected(0))

	// In the submenu the pointer marks its choices, and the choice that opened it keeps its mark.
	open()
	to(6, 3)
	assert.True(t, to(12, 3))
	assert.Equal(t, []int{0, 2}, []int{r.menu.Selected(0), r.menu.Selected(1)})
	assert.False(t, r.menu.Aiming())

	// A submenu on the left is aimed at the same way.
	r = newCascadeRig(t, 30, 10, 19, 0, aimItems())
	to(21, 1)
	require.Equal(t, 2, r.menu.Depth())
	assert.False(t, to(20, 2), "one row down and towards the submenu on the left")
	assert.True(t, to(22, 2), "away from it, the choice takes the mark")
}

// The menus are a layer over the view. A menu covers its own cells, and the rest of the view shows.
func TestACascadeIsALayerOverTheView(t *testing.T) {
	r := newCascadeRig(t, 40, 8, 1, 0, cascadeItems())
	r.hover(0, 1)
	assert.Equal(t, "the view under the menus", r.lines()[6])
}

func TestACascadeWithNoCellOpensInTheMiddle(t *testing.T) {
	r := newCascadeRig(t, 40, 9, 0, 0, cascadeItems())
	r.menu = tml.NewCascade(r.view.UI(), "menu", "app", cascadeItems())
	lines := r.lines()
	assert.Equal(t, "              ╭ app ─────╮", lines[2], "a box 12 by 5 in the middle of 40 by 9")
	assert.Equal(t, "the view under╰──────────╯", lines[6], "it covers its own cells of the view")

	r.hover(0, 0)
	assert.Contains(t, r.lines()[3], "│ Window > ││ New window │", "a submenu sits beside it all the same")
}

func TestACascadePicksTheChoiceThatIsClicked(t *testing.T) {
	r := newCascadeRig(t, 40, 8, 1, 0, cascadeItems())

	assert.Nil(t, r.click(0, 1), "a click on a choice with a submenu picks nothing")
	assert.Equal(t, 2, r.menu.Depth(), "and its submenu is open")

	picked := r.click(1, 0)
	require.NotNil(t, picked)
	assert.Equal(t, "split", picked.Action)

	picked = r.click(0, 2)
	require.NotNil(t, picked)
	assert.Equal(t, "keys", picked.Action)

	_, taken := r.menu.Activate(tml.Event{Kind: tml.Activated, ID: "other", Part: "item:0"})
	assert.False(t, taken, "a click on another element is not the menu's")
	picked, taken = r.menu.Activate(tml.Event{Kind: tml.Activated, ID: "menu"})
	assert.True(t, taken)
	assert.Nil(t, picked, "a click on the border picks nothing")
}

func TestACascadeTakesTheKeys(t *testing.T) {
	r := newCascadeRig(t, 40, 8, 1, 0, cascadeItems())
	key := func(stroke string) *tml.MenuItem {
		t.Helper()
		picked, taken := r.menu.Key(stroke)
		require.True(t, taken, "the menu has a use for %s", stroke)
		r.lines()
		return picked
	}

	_, taken := r.menu.Key("enter")
	assert.False(t, taken, "enter with no choice marked is the host's to answer")

	key("up")
	assert.Equal(t, 2, r.menu.Selected(0), "up from no mark is the last choice")
	key("down")
	assert.Equal(t, 0, r.menu.Selected(0), "the mark goes around the end")
	key("down")
	assert.Nil(t, key("right"))
	assert.Equal(t, 2, r.menu.Depth(), "right opens the submenu")
	assert.Equal(t, 0, r.menu.Selected(1), "with its first choice marked")
	assert.Nil(t, key("right"), "right on a choice with no submenu does nothing")
	key("down")
	assert.Nil(t, key("enter"), "enter opens a submenu too")
	assert.Equal(t, 3, r.menu.Depth())
	key("left")
	key("left")
	assert.Equal(t, 1, r.menu.Depth(), "left closes one submenu")
	key("left")
	assert.Equal(t, 1, r.menu.Depth(), "the first menu stays")
	assert.Equal(t, 1, r.menu.Selected(0))

	key("down")
	picked := key("enter")
	require.NotNil(t, picked)
	assert.Equal(t, "keys", picked.Action)

	_, taken = r.menu.Key("esc")
	assert.False(t, taken, "the host decides what any other key does")
}

func TestACascadePutsASubmenuOnTheLeftAtTheRightEdge(t *testing.T) {
	r := newCascadeRig(t, 30, 8, 18, 0, cascadeItems())
	r.hover(0, 1)
	assert.Equal(t, []string{
		"                  ╭ app ─────╮",
		" ╭───────────────╮│ Window > │",
		" │ Split right   ││ Pane   > │",
		" │ Zoom        > ││ Keys     │",
		" ╰───────────────╯╰──────────╯",
	}, r.lines()[:5])

	// A submenu too tall for the rows under its choice moves up, and stays whole.
	r = newCascadeRig(t, 40, 5, 1, 0, cascadeItems())
	r.hover(0, 1)
	r.hover(1, 1)
	assert.Equal(t, " ╰──────────╯╰───────────────╯╰─────╯", r.lines()[4])
}

func TestACascadeKeepsTheMarkInViewInAMenuWithMoreChoicesThanRows(t *testing.T) {
	var items []tml.MenuItem
	for _, label := range strings.Split("a,b,c,d,e,f,g,h", ",") {
		items = append(items, tml.MenuItem{Label: label, Action: label})
	}
	r := newCascadeRig(t, 20, 5, 0, 0, items)
	// The rows the box shows, with each run of spaces as one.
	shown := func() string { return strings.Join(strings.Fields(strings.Join(r.lines()[1:4], "")), " ") }

	assert.Equal(t, "│ a ││ b ││ c │", shown())
	for range 4 {
		r.menu.Key("down")
	}
	assert.Equal(t, "│ b ││ c ││ d │", shown(), "the menu moves with the mark")
	r.menu.Key("up")
	assert.Equal(t, "│ b ││ c ││ d │", shown(), "and stays while the mark is in view")
	r.menu.Key("up")
	r.menu.Key("up")
	assert.Equal(t, "│ a ││ b ││ c │", shown())
	r.menu.Key("up")
	assert.Equal(t, "│ f ││ g ││ h │", shown(), "around the end, the last run shows")

	// The wheel moves the menu, and stops at both ends.
	wheel := func(delta int) bool {
		moved := r.menu.Scroll(tml.Event{Kind: tml.Scrolled, ID: "menu", Delta: delta})
		r.lines()
		return moved
	}
	assert.False(t, wheel(1), "the last run is the end")
	assert.True(t, wheel(-2))
	assert.Equal(t, "│ d ││ e ││ f │", shown())
	assert.True(t, wheel(-9))
	assert.False(t, wheel(-1), "the first run is the start")
	assert.False(t, r.menu.Scroll(tml.Event{Kind: tml.Scrolled, ID: "other", Delta: 1}))

	// A click names the choice by its place in the whole menu.
	wheel(2)
	picked := r.click(0, 0)
	require.NotNil(t, picked)
	assert.Equal(t, "c", picked.Action)

	// The choices move under a pointer that stays, and the one that comes under it takes the mark.
	assert.Equal(t, []int{2, 2}, []int{r.menu.First(0), r.menu.Selected(0)})
	assert.True(t, wheel(1))
	assert.Equal(t, []int{3, 3}, []int{r.menu.First(0), r.menu.Selected(0)})
}
