// rich_text.go holds the rich text code.

package widgets

import (
	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/widget"
)

var richTextAttrs = []string{"runs", "wrap"}

// richText draws lines of styled runs the host supplies, wrapped like a Text or one row per line.
type richText struct {
	runs *widget.Runs
	// styles is the resolved style of each run, by line, in run order.
	styles  [][]cell.Style
	wrap    bool
	measure widget.Measurer
}

func newRichText(ctx widget.Context) (widget.Native, error) {
	r := &richText{measure: ctx.Measure}
	var err error
	if r.wrap, err = ctx.Attrs.Bool("wrap", true); err != nil {
		return nil, err
	}
	if r.runs, err = richRuns(ctx); err != nil {
		return nil, err
	}
	named := map[string]cell.Style{}
	r.styles = make([][]cell.Style, r.runs.Len())
	for i := range r.runs.Len() {
		line := r.runs.Line(i)
		r.styles[i] = make([]cell.Style, len(line))
		for j, run := range line {
			var style cell.Style
			if run.Style != "" {
				resolved, ok := named[run.Style]
				if !ok {
					if resolved, err = ctx.Style(run.Style); err != nil {
						return nil, ctx.Attrs.Errorf("runs", "line %d, run %d: %v", i, j, err)
					}
					named[run.Style] = resolved
				}
				style = resolved
			}
			if run.HasRaw {
				style = run.Raw.Over(style)
			}
			r.styles[i][j] = style
		}
	}
	return r, nil
}

// richRuns reads the runs attribute, which must be a widget.Runs the host keeps.
func richRuns(ctx widget.Context) (*widget.Runs, error) {
	value, ok := ctx.Attrs.Value("runs")
	if !ok {
		return nil, ctx.Attrs.Errorf("runs", "is required: a widget.Runs")
	}
	src := value.Source()
	// An empty list is no lines, however it was spelled. A list with text in it is not runs.
	if src == nil && value.Type().IsList && len(value.Items()) == 0 {
		return widget.NewRuns(nil), nil
	}
	if src == nil {
		return nil, ctx.Attrs.Errorf("runs", "expected a widget.Runs, got %q", value.String())
	}
	runs, ok := src.(*widget.Runs)
	if !ok {
		return nil, ctx.Attrs.Errorf("runs", "expected a widget.Runs, got %T", src)
	}
	return runs, nil
}

// lines is each line as glyphs, every glyph in the style of its run.
func (r *richText) lines(m cell.Measure) []cell.Line {
	out := make([]cell.Line, r.runs.Len())
	for i := range out {
		for j, run := range r.runs.Line(i) {
			out[i] = append(out[i], m.Text(run.Text, r.styles[i][j])...)
		}
	}
	return out
}

// rows is what the widget draws at a width: every line wrapped the way a Text wraps, or every line as it is.
func (r *richText) rows(m cell.Measure, width int) []cell.Line {
	lines := r.lines(m)
	if !r.wrap || width < 1 {
		return lines
	}
	var rows []cell.Line
	for _, line := range lines {
		rows = append(rows, line.Wrap(width)...)
	}
	return rows
}

func (r *richText) Measure(maxW, _ int) (int, int) {
	lines := r.lines(r.measure)
	natural := 0
	for _, line := range lines {
		natural = max(natural, line.Width())
	}
	if maxW <= 0 || natural <= maxW {
		return natural, len(lines)
	}
	if !r.wrap {
		return maxW, len(lines)
	}
	return maxW, len(r.rows(r.measure, maxW))
}

func (r *richText) Draw(c cell.Canvas) {
	w, _ := c.Size()
	for y, row := range r.rows(c.Measure(), w) {
		c.Line(0, y, row, cell.Style{})
	}
}
