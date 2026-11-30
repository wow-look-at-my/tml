package tml_test

import _ "embed"

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// rows draws a template and returns its lines with the trailing blanks cut.
func rows(t *testing.T, template string, w, h int) []string {
	t.Helper()
	lines := strings.Split(draw(t, app(template), w, h), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return lines
}

// A vertical rule beside wrapped text is as tall as the text. It does not take the height on offer.
func TestAVerticalRuleIsAsTallAsItsRow(t *testing.T) {
	got := rows(t, testAVerticalRuleIsAsTallAsItsRowXml, 30, 12)

	assert.Equal(t, []string{
		"before",
		"│ one two three four five six",
		"│ seven eight nine ten eleven",
		"│ twelve thirteen fourteen",
		"after",
		"",
	}, got[:6])
}

// A row with a fixed height or a star height still gives the rule all of it.
func TestAVerticalRuleFillsAFixedOrStarRow(t *testing.T) {
	fixed := rows(t, `<Stack orientation="horizontal" height="4"><Rule orientation="vertical"/><Text>x</Text></Stack>`, 10, 8)
	assert.Equal(t, []string{"│x", "│", "│", "│", ""}, fixed[:5])

	star := rows(t, `<Stack><Stack orientation="horizontal" height="*"><Rule orientation="vertical"/><Text>x</Text></Stack><Text>end</Text></Stack>`, 10, 4)
	assert.Equal(t, []string{"│x", "│", "│", "end"}, star)
}

// An explicit height on the rule beats its stretch.
func TestAVerticalRuleKeepsAnExplicitHeight(t *testing.T) {
	got := rows(t, `<Stack orientation="horizontal" height="4"><Rule orientation="vertical" height="2"/><Text>x</Text></Stack>`, 10, 4)

	assert.Equal(t, []string{"│x", "│", "", ""}, got)
}

// A horizontal rule in an auto-width column is as wide as the column, so the column does not push its neighbour away.
func TestAHorizontalRuleIsAsWideAsItsColumn(t *testing.T) {
	got := rows(t, `<Stack orientation="horizontal" gap="1"><Stack><Text>head</Text><Rule/></Stack><Text>side</Text></Stack>`, 20, 3)

	assert.Equal(t, []string{"head side", "────", ""}, got)
}

// Along a stack's own axis a rule takes the leftover space, as a star child does.
func TestARuleFillsTheRestOfItsRow(t *testing.T) {
	got := rows(t, `<Stack orientation="horizontal" gap="1" width="*"><Text>Logs</Text><Rule/></Stack>`, 12, 1)

	assert.Equal(t, []string{"Logs ───────"}, got)
}

// An auto grid row is as tall as its text, and the rule in it fills that row.
func TestAVerticalRuleInAGridRowIsAsTallAsTheRow(t *testing.T) {
	got := rows(t, testAVerticalRuleInAGridRowIsAsTallAsTheRowXml, 10, 8)

	assert.Equal(t, []string{"│one two", "│three", "│four five", "│six", " after", ""}, got[:6])
}

//go:embed testdata/test-a-vertical-rule-is-as-tall-as-its-row.xml
var testAVerticalRuleIsAsTallAsItsRowXml string

//go:embed testdata/test-a-vertical-rule-in-a-grid-row-is-as-tall-as-the-row.xml
var testAVerticalRuleInAGridRowIsAsTallAsTheRowXml string
