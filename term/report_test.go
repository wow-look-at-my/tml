package term

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/input"
)

func TestDecoderReadsTheKittyFormOfAKey(t *testing.T) {
	for seq, want := range map[string]input.Key{
		"\x1b[97;1:3u":      {Code: 'a', Action: input.Release},
		"\x1b[97;5:2u":      {Code: 'a', Mod: input.Ctrl, Action: input.Repeat},
		"\x1b[97:65;2;65u":  {Code: 'a', Mod: input.Shift, Shifted: 'A', Text: "A"},
		"\x1b[49:33;2u":     {Code: '1', Mod: input.Shift, Shifted: '!', Text: "!"},
		"\x1b[1094::99;5u":  {Code: 'ц', Mod: input.Ctrl, Base: 'c'},
		"\x1b[97;;228:98u":  {Code: 'a', Text: "äb"},
		"\x1b[116;9u":       {Code: 't', Mod: input.Meta},
		"\x1b[97;193u":      {Code: 'a', Text: "a"},
		"\x1b[1;5:3A":       {Code: input.KeyUp, Mod: input.Ctrl, Action: input.Release},
		"\x1b[3;1:3~":       {Code: input.KeyDelete, Action: input.Release},
		"\x1b[57414u":       {Code: input.KeyEnter},
		"\x1b[57417;2u":     {Code: input.KeyLeft, Mod: input.Shift},
		"\x1b[57401;;50u":   {Code: '2', Text: "2"},
		"\x1b[57441;2u":     {Code: 57441, Mod: input.Shift},
		"\x1b[27u":          {Code: input.KeyEscape},
		"\x1b[13;1:3u":      {Code: input.KeyEnter, Action: input.Release},
		"\x1b[97;2:3;65u":   {Code: 'a', Mod: input.Shift, Action: input.Release},
		"\x1b[32u":          {Code: input.KeySpace, Text: " "},
		"\x1b[0;;228u":      {Text: "ä"},
		"\x1b[57427u":       {Code: 57427},
		"\x1b[P":            {Code: input.KeyF1},
		"\x1b[13~":          {Code: input.KeyF3},
		"\x1b[1;2:2S":       {Code: input.KeyF4, Mod: input.Shift, Action: input.Repeat},
		"\x1b[57358u":       {Code: 57358},
		"\x1b[97;129:1;97u": {Code: 'a', Text: "a"},
	} {
		assert.Equal(t, []any{want}, decode(seq), "%q", seq)
	}
	assert.True(t, input.Key{Code: 57441}.Modifier(), "a shift key on its own")
	assert.True(t, input.Key{Code: 57358}.Modifier(), "caps lock")
	assert.False(t, input.Key{Code: 'a'}.Modifier())
	assert.False(t, input.Key{Code: 57427}.Modifier())
}

func TestDecoderReadsWhatATerminalSaysAboutItself(t *testing.T) {
	assert.Equal(t, []any{
		input.ModeReport{Mode: 2027, State: input.ModeReset},
		input.ModeReport{Mode: 2026, State: input.ModeUnknown},
		input.Scheme{Dark: true},
		input.Scheme{Dark: false},
		input.Keyboard{Flags: 5},
		input.Attributes{},
	}, decode("\x1b[?2027;2$y\x1b[?2026;0$y\x1b[?997;1n\x1b[?997;2n\x1b[?5u\x1b[?62;4c"))
	assert.True(t, input.ModeReport{State: input.ModeAlwaysSet}.Supported())
	assert.False(t, input.ModeReport{}.Supported())

	assert.Equal(t, []any{
		input.ColorReport{Slot: input.SlotForeground, R: 0xff, G: 0xff, B: 0xff},
		input.ColorReport{Slot: input.SlotBackground, R: 0x1e, G: 0x1e, B: 0x2e},
		input.ColorReport{Slot: input.SlotCursor, R: 0xff, G: 0, B: 0x80},
		input.ColorReport{Slot: 9, R: 0xff, G: 0, B: 0},
	}, decode("\x1b]10;rgb:ffff/ffff/ffff\x07\x1b]11;rgb:1e1e/1e1e/2e2e\x1b\\\x1b]12;rgb:f/0/80\x07\x1b]4;9;rgb:ff/00/00\x07"))
	assert.True(t, input.ColorReport{R: 0x1e, G: 0x1e, B: 0x2e}.Dark())
	assert.False(t, input.ColorReport{R: 0xf0, G: 0xf0, B: 0xf0}.Dark())

	assert.Equal(t, []any{
		input.Clipboard{Text: "copied"},
		input.Clipboard{Text: "né"},
		input.Clipboard{},
	}, decode("\x1b]52;c;Y29waWVk\x07\x1b]52;c;bsOp\x1b\\\x1b]52;;\x07"), "what the clipboard holds, with or without padding")
	assert.Empty(t, decode("\x1b]52;c\x07\x1b]52;c;?\x07\x1b]52;c;not base64!\x07"))

	assert.Empty(t, decode("\x1b]11;#000000\x07\x1b]4;300;rgb:0/0/0\x07\x1b]4;x\x07\x1b]11;rgb:0/0\x07\x1b]11;rgb:zz/0/0\x07"+
		"\x1b]11;rgb:00000/0/0\x07\x1b]2;title\x07\x1b[?12;40R\x1b[?996;1n\x1b[?1;2u"),
		"a report in no form a terminal answers in is dropped")
}

func TestAScreenAsksForWhatItsOptionsName(t *testing.T) {
	var out bytes.Buffer
	screen := NewScreen(&out, Options{
		Keyboard: KeysDisambiguate | KeysEvents, Graphemes: true, Scheme: true, Profile: cell.TrueColor,
	})
	require.True(t, screen.Asks())
	require.NoError(t, screen.Enter())
	assert.Equal(t, "\x1b[?1049h\x1b[H\x1b[2J\x1b[?25l\x1b[?2031h\x1b[>3u\x1b[?u\x1b[?2027$p\x1b[?996n\x1b[c", out.String())

	out.Reset()
	require.NoError(t, screen.SetKeyboard(KeysDisambiguate|KeysAll|KeysText))
	require.NoError(t, screen.Clusters())
	require.NoError(t, screen.Title("one"))
	require.NoError(t, screen.Title("two"))
	require.NoError(t, screen.Progress(ProgressRunning, 140))
	assert.Equal(t, "\x1b[=25;1u\x1b[?2027h\x1b[22;0t\x1b]2;one\x07\x1b]2;two\x07\x1b]9;4;1;100\x1b\\", out.String(),
		"the title the window had is saved one time")

	out.Reset()
	require.NoError(t, screen.Leave())
	assert.Equal(t, "\x1b[<u\x1b[?2027l\x1b]9;4;0;0\x1b\\\x1b[23;0t\x1b[?2031l\x1b[?25h\x1b[?1049l", out.String())

	out.Reset()
	require.NoError(t, screen.Leave())
	assert.Equal(t, "\x1b[<u\x1b[?2031l\x1b[?25h\x1b[?1049l", out.String(), "what was put back is not put back again")
}

func TestAScreenThatAsksNothing(t *testing.T) {
	var out bytes.Buffer
	screen := NewScreen(&out, Options{Profile: cell.TrueColor})
	assert.False(t, screen.Asks())
	require.NoError(t, screen.SetKeyboard(KeysAll))
	require.NoError(t, screen.RequestColors())
	require.NoError(t, screen.RequestColors(999, -9))
	assert.Empty(t, out.String())
	require.NoError(t, screen.Progress(ProgressNone, 0))
	out.Reset()
	require.NoError(t, screen.Leave())
	assert.Equal(t, "\x1b[?25h\x1b[?1049l", out.String(), "a progress that was cleared needs no clearing")
}

func TestAScreenSpeaksOutsideTheFrame(t *testing.T) {
	var out bytes.Buffer
	screen := NewScreen(&out, Options{Profile: cell.TrueColor})
	require.NoError(t, screen.Bell())
	require.NoError(t, screen.Notify("", "build \x1bdone"))
	require.NoError(t, screen.Notify("make; all", "done"))
	require.NoError(t, screen.Notify("", "4;ever"))
	require.NoError(t, screen.Dir("box", "/home/me/my dir"))
	require.NoError(t, screen.RequestColors(input.SlotForeground, input.SlotBackground, input.SlotCursor, 0, 255))
	require.NoError(t, screen.RequestClipboard())
	assert.Equal(t, "\x07"+
		"\x1b]9;build done\x1b\\"+
		"\x1b]777;notify;make: all;done\x1b\\"+
		"\x1b]777;notify;;4;ever\x1b\\"+
		"\x1b]7;file://box/home/me/my%20dir\x1b\\"+
		"\x1b]10;?\x1b\\\x1b]11;?\x1b\\\x1b]12;?\x1b\\\x1b]4;0;?\x1b\\\x1b]4;255;?\x1b\\\x1b[c"+
		"\x1b]52;c;?\x1b\\\x1b[c", out.String())
}

func TestAScreenWriterSaysWhereTheNextCellIsAfterACluster(t *testing.T) {
	var out bytes.Buffer
	screen := NewScreen(&out, Options{Profile: cell.TrueColor})
	family := "\U0001F468‍\U0001F469‍\U0001F467"
	require.NoError(t, screen.Draw(row(family+"ok", cell.Style{}, 10)))
	assert.Contains(t, out.String(), family+"\x1b[3Gok")

	out.Reset()
	var plain bytes.Buffer
	document := NewScreen(&plain, Options{Profile: cell.Plain})
	require.NoError(t, document.Draw(row(family+"ok", cell.Style{}, 10)))
	assert.Contains(t, plain.String(), family+"ok", "plain text carries no cursor movement inside a row")
}

func TestStylesSpellTheShapeAndColourOfAnUnderline(t *testing.T) {
	curly := cell.Style{}.Underlined(cell.StrokeCurly, cell.RGB(255, 0, 0))
	assert.Equal(t, "\x1b[4:3;58:2::255:0:0mx\x1b[m", row("x", curly, 1).Encode(cell.TrueColor))
	assert.Contains(t, row("x", curly, 1).Encode(cell.ANSI256), "\x1b[4:3;58:5:", "a palette colour where the terminal has no other")
	assert.Equal(t, "\x1b[4:3mx\x1b[m", row("x", curly, 1).Encode(cell.NoColor))
	single := cell.Style{}.Underlined(cell.StrokeSingle, cell.Indexed(4))
	assert.Equal(t, "\x1b[4;58:5:4mx\x1b[m", row("x", single, 1).Encode(cell.TrueColor))

	over := curly.Over(cell.Style{}.Underlined(cell.StrokeDashed, cell.Indexed(2)))
	assert.Equal(t, curly, over, "a shape and a colour that are stated win")
	assert.Equal(t, curly, cell.Style{}.Over(curly), "a style that states neither keeps what is beneath")
}
