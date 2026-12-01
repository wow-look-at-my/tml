package tml_test

import _ "embed"

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml"
	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/input"
	"github.com/wow-look-at-my/tml/sema"
)

//go:embed testdata/hover-view.xml
var hoverView string

// hoverFrame paints the view with the pointer at a cell, and returns the styled frame.
func hoverFrame(t *testing.T, props tml.Props, x, y int) string {
	t.Helper()
	body := `<Component xmlns="urn:tml:v1" name="App"><Property name="dimmed" type="bool" default="false"/><Template>` +
		hoverView + `</Template></Component>`
	loaded, err := view(t, body, tml.Options{})
	require.NoError(t, err)
	_, err = loaded.Render(props, 20, 3)
	require.NoError(t, err)
	loaded.UI().Update(input.Mouse{X: x, Y: y, Action: input.Motion})
	out, err := loaded.Render(props, 20, 3)
	require.NoError(t, err)
	return out
}

// The detail is darkened until the pointer is on its row, anywhere on the row: the scrim has no id. It takes the
// hover of the area around it.
func TestAScrimInsideAnAreaLiftsWhenTheAreaIsHovered(t *testing.T) {
	away := hoverFrame(t, nil, 0, 2)
	on := hoverFrame(t, nil, 0, 0)

	assert.Equal(t, cell.Strip(away), cell.Strip(on), "a scrim changes colours and moves nothing")
	assert.NotEqual(t, away, on)
	assert.Contains(t, on, "name detail", "hovered, the row is drawn with no colour change between its parts")
	assert.NotContains(t, away, "name detail", "away from the row, the detail takes a colour of its own")
}

// The time on a row shows only while the pointer is on that row. Its cells stay reserved, so the rest of the row does
// not move.
func TestARevealInsideAnAreaShowsOnlyWhileTheAreaIsHovered(t *testing.T) {
	body := `<Component xmlns="urn:tml:v1" name="App"><Template><Stack>` +
		`<Area id="a"><Stack orientation="horizontal" gap="1"><Text>one</Text><Reveal><Text>1s</Text></Reveal><Text>end</Text></Stack></Area>` +
		`<Area id="b"><Stack orientation="horizontal" gap="1"><Text>two</Text><Reveal><Text>2s</Text></Reveal><Text>end</Text></Stack></Area>` +
		`</Stack></Template></Component>`
	loaded, err := view(t, body, tml.Options{})
	require.NoError(t, err)
	frame := func() []string {
		out, err := loaded.Render(nil, 12, 2)
		require.NoError(t, err)
		return strings.Split(cell.Strip(out), "\n")
	}
	frame()
	loaded.UI().Update(input.Mouse{X: 0, Y: 0, Action: input.Motion})
	on := frame()
	assert.Equal(t, "one 1s end", strings.TrimRight(on[0], " "))
	assert.Equal(t, "two    end", strings.TrimRight(on[1], " "), "the other row keeps the cells and draws them blank")

	loaded.UI().Update(input.Mouse{X: 0, Y: 1, Action: input.Motion})
	moved := frame()
	assert.Equal(t, "one    end", strings.TrimRight(moved[0], " "))
	assert.Equal(t, "two 2s end", strings.TrimRight(moved[1], " "))
}

// A scrim that is off is the frame without it.
func TestAScrimTurnsOnFromAProperty(t *testing.T) {
	off := hoverFrame(t, tml.Props{"dimmed": sema.BoolValue(false)}, 0, 0)
	on := hoverFrame(t, tml.Props{"dimmed": sema.BoolValue(true)}, 0, 0)

	assert.Equal(t, cell.Strip(off), cell.Strip(on))
	assert.Contains(t, off, "below")
	assert.NotEqual(t, off, on, "on, the text under it is darkened")
}
