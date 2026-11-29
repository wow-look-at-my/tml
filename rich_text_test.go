package tml_test

import _ "embed"

import (
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml"
	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/widget"
)

//go:embed testdata/rich-theme.xml
var richTheme string

// richView loads a view whose theme declares the styles a run names.
func richView(t *testing.T, template string) *tml.View {
	t.Helper()
	fsys := fstest.MapFS{
		"theme.tml": &fstest.MapFile{Data: []byte(header + richTheme)},
		"app.tml": &fstest.MapFile{Data: []byte(header + `<Component xmlns="urn:tml:v1" name="App">
	<Import src="./theme.tml"/>
	<Property name="answer" type="string[]" default=""/>
	<Template>` + template + `</Template>
</Component>`)},
	}
	view, err := tml.Load(fsys, "app.tml", tml.Options{})
	require.NoError(t, err)
	return view
}

// Through the engine, a RichText takes the rows a Text holding the same string takes, and its named styles come from
// the view's theme.
func TestRichTextWrapsLikeTextInAView(t *testing.T) {
	runs := widget.NewRuns([][]widget.Run{{
		{Text: "call "}, {Text: "frobnicate()", Style: "md.code"}, {Text: " and then "}, {Text: "wait", Style: "md.bold"},
	}})
	const prose = "call frobnicate() and then wait"
	for _, w := range []int{6, 9, 13} {
		width := strconv.Itoa(w)
		view := richView(t, `<Stack orientation="horizontal" gap="1">
		<Text width="`+width+`">`+prose+`</Text>
		<RichText width="`+width+`" runs="{answer}"/>
	</Stack>`)
		frame, err := view.Draw(tml.Props{"answer": runs.Value()}, 40, 10)
		require.NoError(t, err)

		for y, line := range strings.Split(frame.Text(), "\n") {
			cells := []rune(line)
			left := strings.TrimRight(string(cells[:w]), " ")
			right := strings.TrimRight(string(cells[w+1:2*w+1]), " ")
			assert.Equal(t, left, right, "width %d, row %d", w, y)
		}
		found := false
		for y := range 10 {
			for x := w + 1; x < 2*w+1; x++ {
				if frame.At(x, y).Text == "f" {
					assert.Equal(t, cell.Indexed(3), frame.At(x, y).Style.Fg, "the run takes the theme's style")
					found = true
				}
			}
		}
		assert.True(t, found, "width %d draws the code run", w)
	}
}

func TestRichTextUnknownStyleFailsTheFrame(t *testing.T) {
	view := richView(t, `<RichText runs="{answer}"/>`)
	runs := widget.NewRuns([][]widget.Run{{{Text: "x", Style: "md.missing"}}})

	_, err := view.Draw(tml.Props{"answer": runs.Value()}, 20, 2)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown style "md.missing"`)
}
