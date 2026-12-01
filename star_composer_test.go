package tml_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml"
	"github.com/wow-look-at-my/tml/cell"
)

// A star child of a wrapping widget fills the widget, the same as a star child of a plain element. The widget is auto
// sized, so without the star it collapses to no width and its child draws nothing.
func TestAStarChildOfAWrappingWidgetFillsIt(t *testing.T) {
	for _, wrap := range []string{`<Area id="row">`, `<Border>`} {
		end := "</" + strings.Fields(strings.Trim(wrap, "<>"))[0] + ">"
		body := `<Component xmlns="urn:tml:v1" name="App"><Template><Stack>` + wrap +
			`<Stack orientation="horizontal" width="*"><Text>name</Text><Spacer width="*"/><Text>value</Text></Stack>` +
			end + `</Stack></Template></Component>`
		loaded, err := view(t, body, tml.Options{})
		require.NoError(t, err)
		out, err := loaded.Render(nil, 20, 3)
		require.NoError(t, err)
		plain := cell.Strip(out)
		assert.Contains(t, plain, "name", wrap)
		assert.Contains(t, plain, "value", wrap)
		var row string
		for _, line := range strings.Split(plain, "\n") {
			if strings.Contains(line, "name") {
				row = line
			}
		}
		assert.Regexp(t, `name {9,}value`, row, "%s: the star child takes the whole width", wrap)
	}
}
