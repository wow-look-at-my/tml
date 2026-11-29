package cell

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAnOverlineIsWrittenReadAndCounted(t *testing.T) {
	buf := NewBuffer(3, 1)
	buf.Canvas(nil).Text(0, 0, "a ", Style{}.Overline(true))
	assert.Equal(t, "\x1b[53ma \x1b[m ", buf.String())
	assert.Equal(t, 2, buf.Used(0), "a blank with a line over it shows something")

	read := Lines("\x1b[53mx\x1b[55my")[0]
	assert.True(t, read[0].Style.Has(Overline))
	assert.False(t, read[1].Style.Has(Overline))
}
