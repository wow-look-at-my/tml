package term

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml/cell"
)

func TestAScreenSendsAGraphicsCommand(t *testing.T) {
	var out bytes.Buffer
	screen := NewScreen(&out, Options{Profile: cell.TrueColor})

	// A command with nothing to carry is one escape.
	require.NoError(t, screen.Graphics("a=d,d=I,i=7,q=2", nil))
	assert.Equal(t, "\x1b_Ga=d,d=I,i=7,q=2\x1b\\", out.String())

	// A small picture rides in the same escape as its keys. Nothing in the keys ends the escape early.
	out.Reset()
	require.NoError(t, screen.Graphics("a=t,i=7;\x1b\\x", []byte("picture")))
	assert.Equal(t, "\x1b_Ga=t,i=7\\x;"+base64.StdEncoding.EncodeToString([]byte("picture"))+"\x1b\\", out.String())
}

func TestAScreenSetsThePointerAndPutsItBack(t *testing.T) {
	var out bytes.Buffer
	screen := NewScreen(&out, Options{Profile: cell.TrueColor})
	require.NoError(t, screen.Pointer("col-resize\x07;x"))
	assert.Equal(t, "\x1b]22;col-resizex\x1b\\", out.String(), "nothing in the name ends the sequence early")
	out.Reset()
	require.NoError(t, screen.Leave())
	assert.Contains(t, out.String(), "\x1b]22;\x1b\\", "the terminal's own shape comes back")

	// A program that gave the shape back itself has nothing to put back.
	require.NoError(t, screen.Pointer("text"))
	require.NoError(t, screen.Pointer(""))
	out.Reset()
	require.NoError(t, screen.Leave())
	assert.NotContains(t, out.String(), "\x1b]22;")
}

func TestAScreenSendsALargePictureInPieces(t *testing.T) {
	var out bytes.Buffer
	screen := NewScreen(&out, Options{Profile: cell.TrueColor})
	picture := bytes.Repeat([]byte{0, 1, 2, 3, 4, 5, 6}, 1500)
	require.NoError(t, screen.Graphics("a=t,f=32,i=9,q=2", picture))

	pieces := strings.Split(strings.TrimSuffix(out.String(), "\x1b\\"), "\x1b\\")
	require.Greater(t, len(pieces), 2)
	var payload strings.Builder
	for i, piece := range pieces {
		keys, body, ok := strings.Cut(strings.TrimPrefix(piece, "\x1b_G"), ";")
		require.True(t, ok, "piece %d carries a part of the picture", i)
		assert.LessOrEqual(t, len(body), graphicsChunk, "piece %d", i)
		switch {
		case i == 0:
			assert.Equal(t, "a=t,f=32,i=9,q=2,m=1", keys, "the keys go out one time, and say that more follows")
		case i == len(pieces)-1:
			assert.Equal(t, "a=t,q=2,m=0", keys)
		default:
			assert.Equal(t, "a=t,q=2,m=1", keys, "a later piece says again what the command does, and no more")
		}
		payload.WriteString(body)
	}
	got, err := base64.StdEncoding.DecodeString(payload.String())
	require.NoError(t, err)
	assert.Equal(t, picture, got)
}
