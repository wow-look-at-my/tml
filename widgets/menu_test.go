package widgets

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/widget"
	"github.com/wow-look-at-my/tml/widget/widgettest"
)

// drawn is a menu painted at the size it asks for.
func drawn(t *testing.T, pairs map[string]string, maxW int) (lines []string, buf *cell.Buffer) {
	t.Helper()
	m := build(t, "Menu", pairs)
	w, h := m.Measure(maxW, 0)
	buf = widgettest.Draw(m, w, h)
	return buf.Lines(), buf
}

func TestAMenuIsAsWideAsItsLongestLine(t *testing.T) {
	lines, _ := drawn(t, map[string]string{"title": "pane", "items": "Zoom,Even out panes,Close"}, 0)
	assert.Equal(t, []string{
		"╭ pane ──────────╮",
		"│ Zoom           │",
		"│ Even out panes │",
		"│ Close          │",
		"╰────────────────╯",
	}, lines)

	lines, _ = drawn(t, map[string]string{"title": "a title longer than the item", "items": "Zoom"}, 0)
	assert.Equal(t, "╭ a title longer than the item ╮", lines[0], "a longer title sets the width")

	lines, _ = drawn(t, map[string]string{"items": "one"}, 0)
	assert.Equal(t, []string{"╭─────╮", "│ one │", "╰─────╯"}, lines, "a menu needs no title")
}

func TestAMenuStopsAtItsCapAndCutsALongerChoice(t *testing.T) {
	long := strings.Repeat("w", 90)
	m := build(t, "Menu", map[string]string{"items": long})
	w, _ := m.Measure(0, 0)
	assert.Equal(t, menuMaxWidth, w, "the cap when the element names none")

	lines, _ := drawn(t, map[string]string{"items": long, "maxWidth": "12"}, 0)
	assert.Equal(t, "│ wwwwwww… │", lines[1])

	lines, _ = drawn(t, map[string]string{"items": long}, 10)
	assert.Len(t, []rune(lines[0]), 10, "the room on offer is a limit too")

	_, err := tryBuild("Menu", map[string]string{"items": "a", "maxWidth": "4"})
	require.ErrorContains(t, err, "maxWidth")
}

func TestAMenuMarksTheSelectedChoiceFromBorderToBorder(t *testing.T) {
	pairs := map[string]string{"items": "one,two", "selected": "1"}
	_, buf := drawn(t, pairs, 0)
	assert.True(t, buf.At(1, 2).Style.Has(cell.Reverse), "the padding is marked")
	assert.True(t, buf.At(5, 2).Style.Has(cell.Reverse))
	assert.False(t, buf.At(0, 2).Style.Has(cell.Reverse), "the border is not")
	assert.False(t, buf.At(2, 1).Style.Has(cell.Reverse), "and no other choice is")

	pairs["accent"], pairs["accentText"] = ref("accent"), ref("onAccent")
	_, buf = drawn(t, pairs, 0)
	marked := buf.At(2, 2).Style
	assert.False(t, marked.Has(cell.Reverse), "the accent colours take the place of the reversal")
	assert.Equal(t, cell.RGB(255, 0, 0), marked.Bg)
	assert.Equal(t, cell.RGB(255, 255, 255), marked.Fg)
}

func TestAMenuMarksAChoiceThatOpensASubmenu(t *testing.T) {
	lines, buf := drawn(t, map[string]string{"items": "Window,Pane,Keys", "submenus": "0,1", "selected": "1"}, 0)
	assert.Equal(t, []string{
		"╭──────────╮",
		"│ Window > │",
		"│ Pane   > │",
		"│ Keys     │",
		"╰──────────╯",
	}, lines, "the marks share the last column, and every row keeps room for one")
	assert.True(t, buf.At(9, 2).Style.Has(cell.Reverse), "the mark of the selected choice is marked with it")

	lines, _ = drawn(t, map[string]string{"items": "a long choice,b", "submenus": "0", "maxWidth": "12"}, 0)
	assert.Equal(t, "│ a lon… > │", lines[1], "a cut choice keeps its mark")

	lines, _ = drawn(t, map[string]string{"items": "one,two"}, 0)
	assert.Equal(t, "│ one │", lines[1], "a menu with no submenu keeps no room for a mark")

	for _, bad := range []string{"2", "-1", "x"} {
		_, err := tryBuild("Menu", map[string]string{"items": "one,two", "submenus": bad})
		require.ErrorContains(t, err, "submenus", "%q names no choice", bad)
	}
}

func TestAMenuNamesTheChoiceUnderAPoint(t *testing.T) {
	m := build(t, "Menu", map[string]string{"items": "one,two"}).(widget.Parted)
	assert.Equal(t, "", m.Part(3, 0), "the top border is no choice")
	assert.Equal(t, "item:0", m.Part(3, 1))
	assert.Equal(t, "item:1", m.Part(3, 2))
	assert.Equal(t, "", m.Part(3, 3))
}

func tall(t *testing.T, first string) (widget.Native, []string) {
	t.Helper()
	m := build(t, "Menu", map[string]string{"items": "a,b,c,d,e,f,g,h,i,j", "first": first})
	w, _ := m.Measure(0, 0)
	return m, widgettest.Draw(m, w, 6).Lines()
}

func TestAMenuWithMoreChoicesThanRowsShowsARunOfThem(t *testing.T) {
	m, lines := tall(t, "3")
	require.Len(t, lines, 6)
	for row, choice := range []string{"d", "e", "f", "g"} {
		assert.Contains(t, lines[1+row], choice)
	}
	assert.Contains(t, lines[0], "▲", "choices are cut off above")
	assert.Contains(t, lines[5], "▼", "and below")

	// A choice keeps its place in the whole menu, and the border under the last row is no choice.
	parted := m.(widget.Parted)
	assert.Equal(t, "item:3", parted.Part(2, 1))
	assert.Equal(t, "item:6", parted.Part(2, 4))
	assert.Equal(t, "", parted.Part(2, 5))
}

func TestAMenuKeepsItsBoxFullAtBothEnds(t *testing.T) {
	_, lines := tall(t, "0")
	assert.Contains(t, lines[1], "a")
	assert.NotContains(t, lines[0], "▲", "nothing is cut off above the first choice")
	assert.Contains(t, lines[5], "▼")

	m, lines := tall(t, "99")
	assert.Contains(t, lines[1], "g", "a first past the end is held to the last full run")
	assert.Contains(t, lines[4], "j")
	assert.Contains(t, lines[0], "▲")
	assert.NotContains(t, lines[5], "▼", "nothing is cut off below the last choice")
	assert.Equal(t, "item:9", m.(widget.Parted).Part(2, 4))
}

func TestAMenuAsksForNoMoreRowsThanItIsOffered(t *testing.T) {
	m := build(t, "Menu", map[string]string{"items": "a,b,c,d,e,f,g,h,i,j"})
	_, h := m.Measure(0, 0)
	assert.Equal(t, 12, h, "every choice and the border")
	_, h = m.Measure(0, 8)
	assert.Equal(t, 8, h)
}

// A canvas moves a menu back inside. The layout tests cover the move.
func TestAMenuAsksItsCanvasToKeepItWhole(t *testing.T) {
	assert.True(t, build(t, "Menu", nil).(widget.Contained).Contained())
}
