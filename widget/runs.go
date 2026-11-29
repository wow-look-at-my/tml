// runs.go holds Runs, lines of styled text the host hands over whole.

package widget

import (
	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/sema"
)

// Run is a stretch of text in one style.
type Run struct {
	Text string
	// Style names a style of the view's themes, as a style attribute does. Empty is the element's own style.
	Style string
	// Raw is a literal style for text whose colours are the program's, not the document's.
	Raw    cell.Style
	HasRaw bool
}

// Runs is lines of text, each a list of runs. The host builds it when its text
// changes and passes the same value on every frame.
type Runs struct {
	lines [][]Run
}

// NewRuns takes the runs of each line. A line with no runs is a blank line.
func NewRuns(lines [][]Run) *Runs { return &Runs{lines: lines} }

// Len is how many lines there are.
func (r *Runs) Len() int {
	if r == nil {
		return 0
	}
	return len(r.lines)
}

// Line is the runs of line i.
func (r *Runs) Line(i int) []Run { return r.lines[i] }

// Value is the runs as a property value, for a host's Props.
func (r *Runs) Value() sema.Value { return sema.SourceValue(r) }
