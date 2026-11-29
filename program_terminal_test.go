package tml_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml"
	"github.com/wow-look-at-my/tml/input"
	"github.com/wow-look-at-my/tml/term"
)

func wrote(t *testing.T, run *typed, want, why string) {
	t.Helper()
	require.Eventually(t, func() bool { return strings.Contains(run.out.String(), want) },
		5*time.Second, 5*time.Millisecond, why)
}

// A program asks the terminal only what its options name, and hands each answer to the app.
func TestAProgramHasTheConversationItsOptionsAskFor(t *testing.T) {
	t.Serial("the program binds its view to the process inspector")
	exclusive(t)
	run := startTyped(t, tml.ProgramOptions{Keyboard: term.KeysDisambiguate, Focus: true, Graphemes: true, Scheme: true})
	wrote(t, run, "\x1b[?1004h\x1b[?2031h\x1b[>1u\x1b[?u\x1b[?2027$p\x1b[?996n\x1b[c", "the questions follow the modes")

	run.typeBytes(t, "\x1b[?1u\x1b[?2027;2$y\x1b[?997;1n\x1b[I\x1b[?62c")
	assert.Equal(t, tml.KeyboardReport{Flags: 1}, waitFor[tml.KeyboardReport](t, run.app.got))
	assert.Equal(t, tml.ModeReport{Mode: tml.GraphemeMode, State: input.ModeReset}, waitFor[tml.ModeReport](t, run.app.got))
	assert.Equal(t, tml.Scheme{Dark: true}, waitFor[tml.Scheme](t, run.app.got))
	assert.Equal(t, tml.Focus{Gained: true}, waitFor[tml.Focus](t, run.app.got))
	wrote(t, run, "\x1b[?2027h", "a terminal that has the mode off gets it turned on")

	run.program.RequestColors(input.SlotBackground)
	wrote(t, run, "\x1b]11;?\x1b\\\x1b[c", "a question ends with the one whose answer comes last")
	run.typeBytes(t, "\x1b]11;rgb:0000/0000/0000\x07\x1b[?62c")
	assert.Equal(t, tml.ColorReport{Slot: input.SlotBackground}, waitFor[tml.ColorReport](t, run.app.got))

	run.program.RequestClipboard()
	wrote(t, run, "\x1b]52;c;?\x1b\\\x1b[c", "the clipboard is asked for the same way")
	run.typeBytes(t, "\x1b]52;c;aGVsZA==\x1b\\\x1b[?62c")
	assert.Equal(t, tml.ClipboardReport{Text: "held"}, waitFor[tml.ClipboardReport](t, run.app.got))

	run.program.SetKeyboard(term.KeysDisambiguate | term.KeysEvents)
	run.program.Bell()
	run.program.Notify("", "done")
	run.program.SetProgress(term.ProgressRunning, 40)
	run.program.SetDir("box", "/src")
	wrote(t, run, "\x1b[=3;1u\x07\x1b]9;done\x1b\\\x1b]9;4;1;40\x1b\\\x1b]7;file://box/src\x1b\\", "each goes out in the order it was asked")

	run.program.Quit()
	require.NoError(t, waitResult(t, run.result))
	assert.Contains(t, run.out.String(), "\x1b[<u\x1b[?2027l\x1b]9;4;0;0\x1b\\", "the terminal gets back what the program changed")
}

// A release is not a press, so it must not press the button the keyboard is on.
func TestAKeyComingUpIsForTheAppAlone(t *testing.T) {
	t.Serial("the program binds its view to the process inspector")
	exclusive(t)
	run := startTyped(t, tml.ProgramOptions{Keyboard: term.KeysDisambiguate | term.KeysEvents})
	wrote(t, run, "hello", "the first frame")

	run.typeBytes(t, "\x1b[13;1:3u\x1b[57441;2u\x1b[99;5:3u")
	assert.Equal(t, tml.Key{Code: input.KeyEnter, Action: input.Release}, waitFor[tml.Key](t, run.app.got))
	assert.Equal(t, tml.Key{Code: 57441, Mod: input.Shift}, waitFor[tml.Key](t, run.app.got))
	assert.Equal(t, tml.Key{Code: 'c', Mod: input.Ctrl, Action: input.Release}, waitFor[tml.Key](t, run.app.got))
	assert.True(t, none[tml.Event](run.app.got, 100*time.Millisecond), "the ring made nothing of them")

	run.program.Quit()
	assert.NoError(t, waitResult(t, run.result), "a ctrl+c that came up did not interrupt")
}

// A terminal that never answers must not hold a program that ends for longer than a moment.
func TestAProgramDoesNotWaitLongForAnAnswer(t *testing.T) {
	t.Serial("the program binds its view to the process inspector")
	exclusive(t)
	run := startTyped(t, tml.ProgramOptions{Scheme: true})
	wrote(t, run, "\x1b[?996n\x1b[c", "the question")
	run.program.Quit()
	assert.NoError(t, waitResult(t, run.result))
}

// A program with no input reads no answer, so it asks nothing.
func TestAProgramWithNoInputAsksNothing(t *testing.T) {
	t.Serial("the program binds its view to the process inspector")
	exclusive(t)
	app := newRecordApp("hello")
	out := &syncBuffer{}
	p, err := tml.NewProgram(loadDoc(t, programDoc), app, tml.ProgramOptions{
		NoInput: true, Output: out, Width: programWidth, Height: programHeight,
		Keyboard: term.KeysDisambiguate, Focus: true, Graphemes: true, Scheme: true,
	})
	require.NoError(t, err)
	result := runProgram(t, p)
	require.Eventually(t, func() bool { return onScreen(out.String(), "hello") }, 5*time.Second, 5*time.Millisecond)
	p.Quit()
	require.NoError(t, waitResult(t, result))
	for _, question := range []string{"\x1b[>1u", "\x1b[?u", "\x1b[?2027$p", "\x1b[?996n", "\x1b[c", "\x1b[?1004h", "\x1b[?2031h"} {
		assert.NotContains(t, out.String(), question)
	}
}
