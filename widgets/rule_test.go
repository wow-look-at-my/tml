package widgets

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/widget"
	"github.com/wow-look-at-my/tml/widget/widgettest"
)

func TestRuleFillsItsSpace(t *testing.T) {
	rule := build(t, "Rule", nil)

	w, h := rule.Measure(10, 1)
	assert.Equal(t, []int{1, 1}, []int{w, h}, "a rule asks for one cell, so it never sizes its parent")
	stretchW, stretchH := rule.(widget.Stretcher).Stretch()
	assert.Equal(t, []bool{true, false}, []bool{stretchW, stretchH}, "layout gives it the width instead")
	assert.Equal(t, "──────────", widgettest.Text(rule, 10, 1))
}

func TestRuleBreaksForItsTitle(t *testing.T) {
	rule := build(t, "Rule", map[string]string{"title": "Logs", "char": "="})

	assert.Equal(t, "= Logs =====", widgettest.Text(rule, 12, 1))
}

// A title wider than the space must not produce a negative run of characters, which is what a naive subtraction does.
// The title then starts at the left edge and the canvas cuts it.
func TestRuleSurvivesTooLittleSpace(t *testing.T) {
	rule := build(t, "Rule", map[string]string{"title": "Logs"})

	assert.Equal(t, " Lo", widgettest.Text(rule, 3, 1))
}

func TestRuleColoursItsLineButNotItsTitle(t *testing.T) {
	buf := widgettest.Draw(build(t, "Rule", map[string]string{"title": "A", "color": ref("danger")}), 6, 1)

	assert.Equal(t, cell.Indexed(9), buf.At(0, 0).Style.Fg)
	assert.False(t, buf.At(2, 0).Style.Fg.IsSet(), "the title is drawn plain")
	assert.Equal(t, cell.Indexed(9), buf.At(5, 0).Style.Fg)
}

func TestVerticalRuleIsOneColumn(t *testing.T) {
	rule := build(t, "Rule", map[string]string{"orientation": "vertical"})

	w, h := rule.Measure(10, 3)
	assert.Equal(t, []int{1, 1}, []int{w, h}, "the height on offer is not the height of the row")
	stretchW, stretchH := rule.(widget.Stretcher).Stretch()
	assert.Equal(t, []bool{false, true}, []bool{stretchW, stretchH})
	assert.Equal(t, "│\n│\n│", widgettest.Text(rule, 1, 3))
}
