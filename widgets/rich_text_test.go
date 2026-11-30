package widgets

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/sema"
	"github.com/wow-look-at-my/tml/widget"
	"github.com/wow-look-at-my/tml/widget/widgettest"
)

// richStyles stands in for the view's style sheet.
func richStyles(name string) (cell.Style, error) {
	switch name {
	case "md.bold":
		return cell.Style{}.Bold(true), nil
	case "md.code":
		return cell.Style{Fg: cell.Indexed(3)}, nil
	}
	return cell.Style{}, fmt.Errorf("unknown style %q", name)
}

func tryRich(runs sema.Value, wrap string) (widget.Native, error) {
	values := map[string]sema.Value{"runs": runs}
	order := []string{"runs"}
	if wrap != "" {
		values["wrap"] = sema.StringValue(wrap)
		order = append(order, "wrap")
	}
	factory, _ := Library().Factory("RichText")
	return factory.Build(widget.Context{
		Attrs:  widget.NewAttrs("RichText", values, order),
		Theme:  theme(false),
		Styles: richStyles,
	})
}

func rich(t *testing.T, wrap string, lines ...[]widget.Run) widget.Native {
	t.Helper()
	native, err := tryRich(widget.NewRuns(lines).Value(), wrap)
	require.NoError(t, err)
	return native
}

func plain(text string) widget.Run { return widget.Run{Text: text} }

func named(text, style string) widget.Run { return widget.Run{Text: text, Style: style} }

func TestRichTextStylesEachRunOnItsOwnCells(t *testing.T) {
	native := rich(t, "", []widget.Run{plain("a "), named("bold", "md.bold"), plain(" "), named("x()", "md.code")})
	buf := widgettest.Draw(native, 0, 0)

	assert.Equal(t, "a bold x()", buf.Text())
	assert.False(t, buf.At(0, 0).Style.Has(cell.Bold))
	for x := 2; x < 6; x++ {
		assert.True(t, buf.At(x, 0).Style.Has(cell.Bold), "column %d is in the bold run", x)
	}
	assert.False(t, buf.At(6, 0).Style.Has(cell.Bold))
	assert.Equal(t, cell.Indexed(3), buf.At(7, 0).Style.Fg)
	assert.False(t, buf.At(2, 0).Style.Fg.IsSet())
}

// The runs of a line break where a Text holding the same string breaks, because both wrap with cell's own call.
func TestRichTextWrapsWhereTextWraps(t *testing.T) {
	cases := []struct {
		name string
		runs []widget.Run
	}{
		{"words", []widget.Run{plain("the quick "), named("brown", "md.bold"), plain(" fox jumps over")}},
		{"a run boundary inside a word", []widget.Run{plain("supercali"), named("fragilistic", "md.code"), plain(" expi-ali docious")}},
		{"a wide glyph at the edge", []widget.Run{plain("ab"), named("日本語", "md.bold"), plain(" 漢字 cd")}},
	}
	for _, tc := range cases {
		var text strings.Builder
		for _, run := range tc.runs {
			text.WriteString(run.Text)
		}
		for _, width := range []int{3, 4, 5, 7, 9, 12} {
			t.Run(fmt.Sprintf("%s at %d", tc.name, width), func(t *testing.T) {
				native := rich(t, "", tc.runs)
				want := cell.Measure(nil).Wrap(text.String(), width)

				w, h := native.Measure(width, 0)
				assert.LessOrEqual(t, w, width)
				require.Equal(t, len(want), h, "the measured height is the rows drawn")
				got := widgettest.Draw(native, width, h).Lines()
				for i, row := range want {
					assert.Equal(t, row.String(), strings.TrimRight(got[i], " "), "row %d", i)
				}
			})
		}
	}
}

// A run's style follows its characters onto the next row.
func TestRichTextKeepsARunsStyleAcrossABreak(t *testing.T) {
	native := rich(t, "", []widget.Run{plain("aa "), named("bbb ccc", "md.bold")})
	buf := widgettest.Draw(native, 6, 2)

	assert.Equal(t, "aa bbb\nccc   ", buf.Text())
	assert.True(t, buf.At(0, 1).Style.Has(cell.Bold))
	assert.False(t, buf.At(0, 0).Style.Has(cell.Bold))
}

func TestRichTextWithoutWrapClipsEachLine(t *testing.T) {
	native := rich(t, "false",
		[]widget.Run{plain("0123456789")},
		nil,
		[]widget.Run{plain("ab"), named("漢字", "md.bold")},
	)

	w, h := native.Measure(5, 0)
	assert.Equal(t, 5, w)
	assert.Equal(t, 3, h, "one row per line, the empty one included")
	assert.Equal(t, "01234\n     \nab漢 ", widgettest.Text(native, 5, 3), "a wide glyph cut by the edge leaves a blank")
}

func TestRichTextEmptyLineIsOneBlankRow(t *testing.T) {
	native := rich(t, "", []widget.Run{plain("a")}, nil, []widget.Run{plain("b")})

	_, h := native.Measure(10, 0)
	assert.Equal(t, 3, h)
	assert.Equal(t, "a\n\nb", text(native, 10, 3))
}

// Raw is a literal style from the program, laid over the named style.
func TestRichTextRawColoursReachTheCells(t *testing.T) {
	native := rich(t, "false", []widget.Run{
		{Text: "a", Raw: cell.Style{Fg: cell.Indexed(1)}, HasRaw: true},
		{Text: "b", Raw: cell.Style{Bg: cell.Indexed(200)}, HasRaw: true},
		{Text: "c", Raw: cell.Style{Fg: cell.RGB(1, 2, 3), Bg: cell.RGB(4, 5, 6)}, HasRaw: true},
		{Text: "d", Style: "md.code", Raw: cell.Style{}.Bold(true), HasRaw: true},
		{Text: "e", Style: "md.code", Raw: cell.Style{Fg: cell.Indexed(9)}, HasRaw: true},
	})
	buf := widgettest.Draw(native, 5, 1)

	assert.Equal(t, cell.Indexed(1), buf.At(0, 0).Style.Fg)
	assert.Equal(t, cell.Indexed(200), buf.At(1, 0).Style.Bg)
	assert.Equal(t, cell.RGB(1, 2, 3), buf.At(2, 0).Style.Fg)
	assert.Equal(t, cell.RGB(4, 5, 6), buf.At(2, 0).Style.Bg)
	assert.Equal(t, cell.Indexed(3), buf.At(3, 0).Style.Fg, "the named style is beneath the raw one")
	assert.True(t, buf.At(3, 0).Style.Has(cell.Bold))
	assert.Equal(t, cell.Indexed(9), buf.At(4, 0).Style.Fg, "the raw style wins")
}

func TestRichTextRejectsAnUnknownStyle(t *testing.T) {
	_, err := tryRich(widget.NewRuns([][]widget.Run{{plain("a")}, {named("b", "md.nope")}}).Value(), "")

	require.Error(t, err)
	assert.Contains(t, err.Error(), `<RichText> runs: line 1, run 0: unknown style "md.nope"`)
}

// A context with no style sheet knows no style, so a name still fails rather than draws plain.
func TestRichTextWithoutAStyleSheetRejectsAName(t *testing.T) {
	factory, _ := Library().Factory("RichText")
	runs := widget.NewRuns([][]widget.Run{{named("b", "md.bold")}})
	_, err := factory.Build(widget.Context{Attrs: widget.NewAttrs("RichText",
		map[string]sema.Value{"runs": runs.Value()}, []string{"runs"})})

	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown style "md.bold"`)
}

func TestRichTextRunsMustBeRuns(t *testing.T) {
	_, err := tryRich(sema.StringValue("hello"), "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `<RichText> runs: expected a widget.Runs, got "hello"`)

	_, err = tryRich(sema.ListValue([]string{"a"}), "")
	require.Error(t, err, "a list with text in it is not runs")
	assert.Contains(t, err.Error(), "<RichText> runs: expected a widget.Runs")

	_, err = tryRich(widget.NewRows([][]string{{"a"}}).Value(), "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "<RichText> runs: expected a widget.Runs, got *widget.Rows")

	factory, _ := Library().Factory("RichText")
	_, err = factory.Build(widget.Context{Attrs: widget.NewAttrs("RichText", nil, nil)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "<RichText> runs: is required")

	_, err = tryRich(widget.NewRuns(nil).Value(), "maybe")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "<RichText> wrap")
}

func TestRichTextWithNoLinesDrawsNothing(t *testing.T) {
	for _, wrap := range []string{"true", "false"} {
		native := rich(t, wrap)

		w, h := native.Measure(10, 5)
		assert.Equal(t, 0, w)
		assert.Equal(t, 0, h)
		assert.Equal(t, "   \n   ", widgettest.Text(native, 3, 2))
	}
}

// An empty list is no lines, so a file of typed values can spell a RichText with nothing to draw.
func TestRichTextTakesAnEmptyListAsNoLines(t *testing.T) {
	native, err := tryRich(sema.ListValue(nil), "")
	require.NoError(t, err)
	w, h := native.Measure(10, 5)
	assert.Equal(t, 0, w)
	assert.Equal(t, 0, h)
}
