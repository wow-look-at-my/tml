package tml_test

import (
	"os"
	"sync"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/tml"
)

// signalOnFirstWrite sends SIGTERM to the process when the program writes its first byte.
type signalOnFirstWrite struct {
	syncBuffer
	once sync.Once
	err  error
}

func (w *signalOnFirstWrite) Write(p []byte) (int, error) {
	w.once.Do(func() { w.err = syscall.Kill(os.Getpid(), syscall.SIGTERM) })
	return w.syncBuffer.Write(p)
}

// A signal that arrives with the first byte on screen finds the program's handler, so the program ends in order.
func TestASignalAtTheFirstByteEndsTheProgramInOrder(t *testing.T) {
	t.Serial("the test sends SIGTERM to the whole process, which every running program would also receive")
	exclusive(t)
	out := &signalOnFirstWrite{}
	p, err := tml.NewProgram(loadDoc(t, programDoc), newRecordApp("hello"), tml.ProgramOptions{
		NoInput: true, Output: out, Width: programWidth, Height: programHeight,
	})
	require.NoError(t, err)
	result := runProgram(t, p)
	require.ErrorIs(t, waitResult(t, result), tml.ErrInterrupted)
	require.NoError(t, out.err)
}
