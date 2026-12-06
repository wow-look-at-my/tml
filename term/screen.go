// screen.go holds Options.

package term

import (
	"encoding/base64"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/wow-look-at-my/tml/cell"
	"github.com/wow-look-at-my/tml/input"
)

// Options say how a Screen uses the terminal.
type Options struct {
	// Inline draws the frame in place, below what the terminal already shows, and leaves the scrollback alone.
	Inline bool
	// Mouse asks the terminal to report the pointer: buttons, the wheel and motion.
	Mouse bool
	// Scroll asks for the distance of a scroll rather than its notches. It needs Mouse, and a terminal that has a later mode.
	Scroll bool
	// Paste asks for pasted text as one value rather than as keys.
	Paste bool
	// Focus asks to be told when the terminal window gains or loses the focus.
	Focus bool
	// Keyboard is the flags of the kitty keyboard protocol to ask for. Zero leaves the terminal's keys as they are.
	Keyboard int
	// Graphemes asks whether the terminal measures text by grapheme cluster, and turns that on where it can.
	Graphemes bool
	// Scheme asks which colour scheme the terminal shows, and to be told when it changes.
	Scheme bool
	// Profile is how much colour the terminal shows.
	Profile cell.Profile
}

// The flags of the kitty keyboard protocol.
const (
	// KeysDisambiguate reports escape, and a key held with ctrl or alt, in a form no other key shares.
	KeysDisambiguate = 1 << iota
	// KeysEvents reports a key that repeats and a key that is released.
	KeysEvents
	// KeysAlternates reports the shifted key and the key of the US layout.
	KeysAlternates
	// KeysAll reports every key as a sequence, the keys that type text included.
	KeysAll
	// KeysText reports the text a key types beside the key.
	KeysText
)

// The states of a progress report.
const (
	ProgressNone = iota
	ProgressRunning
	ProgressError
	ProgressUnknown
	ProgressPaused
)

// Screen draws frames on a terminal. It keeps the last frame, and writes only the cells that changed.
type Screen struct {
	out  io.Writer
	opts Options
	// prev is the frame on screen, or nil when the next draw must repaint everything.
	prev *cell.Buffer
	// last is the newest frame handed to Draw, kept so an inline print can draw the region again.
	last *cell.Buffer
	// drawn is how many rows an inline region takes on screen.
	drawn int
	b     strings.Builder
	// titled, progressing, clustered and pointing say what Leave must put back.
	titled, progressing, clustered, pointing bool
}

// NewScreen returns a screen that writes to out. Nothing is written until Enter.
func NewScreen(out io.Writer, opts Options) *Screen {
	return &Screen{out: out, opts: opts}
}

const (
	syncOn  = "\x1b[?2026h"
	syncOff = "\x1b[?2026l"
	// gapLimit is how many unchanged cells a rewrite runs over before it stops and moves the cursor instead.
	gapLimit = 6
)

// modes is the sequence that turns the optional reports on or off.
func (s *Screen) modes(set string) string {
	var b strings.Builder
	if s.opts.Mouse {
		b.WriteString("\x1b[?1000" + set + "\x1b[?1003" + set + "\x1b[?1006" + set)
	}
	if s.opts.Mouse && s.opts.Scroll {
		b.WriteString("\x1b[?5523" + set)
	}
	if s.opts.Paste {
		b.WriteString("\x1b[?2004" + set)
	}
	if s.opts.Focus {
		b.WriteString("\x1b[?1004" + set)
	}
	if s.opts.Scheme {
		b.WriteString("\x1b[?2031" + set)
	}
	return b.String()
}

// attributes asks the terminal for its device attributes. The answer follows the answers to every earlier question.
const attributes = "\x1b[c"

// Asks reports whether Enter asks the terminal a question.
func (s *Screen) Asks() bool { return s.opts.Keyboard > 0 || s.opts.Graphemes || s.opts.Scheme }

// Enter takes the terminal: the alternate screen unless inline, a hidden cursor, and the reports the options ask for.
func (s *Screen) Enter() error {
	seq := "\x1b[?25l" + s.modes("h")
	if !s.opts.Inline {
		seq = "\x1b[?1049h\x1b[H\x1b[2J" + seq
	}
	if s.opts.Keyboard > 0 {
		seq += "\x1b[>" + strconv.Itoa(s.opts.Keyboard) + "u\x1b[?u"
	}
	if s.opts.Graphemes {
		seq += "\x1b[?2027$p"
	}
	if s.opts.Scheme {
		seq += "\x1b[?996n"
	}
	if s.Asks() {
		seq += attributes
	}
	_, err := io.WriteString(s.out, seq)
	return err
}

// restores is what puts back the state the program changed outside the frame.
func (s *Screen) restores() string {
	var b strings.Builder
	if s.opts.Keyboard > 0 {
		b.WriteString("\x1b[<u")
	}
	if s.clustered {
		b.WriteString("\x1b[?2027l")
	}
	if s.progressing {
		b.WriteString("\x1b]9;4;0;0\x1b\\")
	}
	if s.titled {
		b.WriteString("\x1b[23;0t")
	}
	if s.pointing {
		b.WriteString("\x1b]22;\x1b\\")
	}
	s.clustered, s.progressing, s.titled, s.pointing = false, false, false, false
	return b.String()
}

// Pointer sets the shape of the mouse pointer over the terminal, by its CSS name such as "text" or "pointer". An
// empty name is the terminal's own shape. Leave puts that shape back.
func (s *Screen) Pointer(shape string) error {
	shape = strings.Map(func(r rune) rune {
		if r == '-' || r >= 'a' && r <= 'z' {
			return r
		}
		return -1
	}, shape)
	s.pointing = shape != ""
	_, err := io.WriteString(s.out, "\x1b]22;"+shape+"\x1b\\")
	return err
}

// Leave gives the terminal back. An inline region comes off the screen, and what was printed above it stays.
func (s *Screen) Leave() error {
	seq := s.restores() + s.modes("l") + "\x1b[?25h"
	if s.opts.Inline {
		seq = "\r\x1b[J" + s.clears() + seq
	} else {
		seq = s.clears() + seq + "\x1b[?1049l"
	}
	s.prev, s.last, s.drawn = nil, nil, 0
	_, err := io.WriteString(s.out, seq)
	return err
}

// Invalidate makes the next Draw repaint every cell. A resize needs it: the terminal moved what it showed.
func (s *Screen) Invalidate() { s.prev = nil }

// clears is what removes the images of the frame on screen.
func (s *Screen) clears() string {
	if s.prev == nil {
		return ""
	}
	var seqs []string
	for _, p := range s.prev.Placements {
		if p.Clear != "" && !slices.Contains(seqs, p.Clear) {
			seqs = append(seqs, p.Clear)
		}
	}
	return strings.Join(seqs, "")
}

// Clipboard sets the system clipboard to text with a later OSC. The terminal decides whether to honour it.
func (s *Screen) Clipboard(text string) error {
	_, err := io.WriteString(s.out, "\x1b]52;c;"+base64.StdEncoding.EncodeToString([]byte(text))+"\x07")
	return err
}

// RequestClipboard asks the terminal what the system clipboard holds. The terminal decides whether to answer.
func (s *Screen) RequestClipboard() error {
	_, err := io.WriteString(s.out, "\x1b]52;c;?\x1b\\"+attributes)
	return err
}

// clean is text without the control characters that would end a sequence early.
func clean(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
}

// Title names the terminal's window with a later OSC. The first call saves the name the window had, and Leave
// puts that name back.
func (s *Screen) Title(text string) error {
	seq := "\x1b]2;" + clean(text) + "\x07"
	if !s.titled {
		s.titled = true
		seq = "\x1b[22;0t" + seq
	}
	_, err := io.WriteString(s.out, seq)
	return err
}

// SetKeyboard changes the key reports the terminal sends. It does nothing on a screen that asked for none.
func (s *Screen) SetKeyboard(flags int) error {
	if s.opts.Keyboard <= 0 {
		return nil
	}
	_, err := io.WriteString(s.out, "\x1b[="+strconv.Itoa(flags)+";1u")
	return err
}

// Clusters turns on the terminal's measure of text by grapheme cluster. Leave turns it off again.
func (s *Screen) Clusters() error {
	s.clustered = true
	_, err := io.WriteString(s.out, "\x1b[?2027h")
	return err
}

// Bell rings the terminal's bell.
func (s *Screen) Bell() error {
	_, err := io.WriteString(s.out, "\x07")
	return err
}

// Notify asks the terminal for a desktop notification. An empty title leaves the terminal to pick one.
func (s *Screen) Notify(title, body string) error {
	title, body = clean(title), clean(body)
	seq := "\x1b]9;" + body + "\x1b\\"
	// A body that starts with a number and a semicolon reads as another command in the short form.
	if digits := strings.TrimLeft(body, "0123456789"); title != "" || (digits != body && strings.HasPrefix(digits, ";")) {
		seq = "\x1b]777;notify;" + strings.ReplaceAll(title, ";", ":") + ";" + body + "\x1b\\"
	}
	_, err := io.WriteString(s.out, seq)
	return err
}

// Progress shows how far a task is on the terminal's window: one of the Progress states, and a percentage.
func (s *Screen) Progress(state, percent int) error {
	s.progressing = state != ProgressNone
	percent = min(max(percent, 0), 100)
	_, err := io.WriteString(s.out, "\x1b]9;4;"+strconv.Itoa(state)+";"+strconv.Itoa(percent)+"\x1b\\")
	return err
}

// Dir tells the terminal the directory the program works in, on the named host.
func (s *Screen) Dir(host, path string) error {
	u := url.URL{Scheme: "file", Host: host, Path: path}
	_, err := io.WriteString(s.out, "\x1b]7;"+u.String()+"\x1b\\")
	return err
}

// graphicsChunk is the most payload one graphics escape carries. The protocol sets the limit.
const graphicsChunk = 4096

// Graphics sends one command of the kitty graphics protocol. Its control keys, and a payload that goes out in
// base64, in as many escapes as the protocol's limit asks for. A host that draws an image as placeholder cells
// sends the picture this way, outside the frame.
func (s *Screen) Graphics(control string, payload []byte) error {
	control = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == ';' {
			return -1
		}
		return r
	}, control)
	// A later piece says again what the command does and how quiet its answer is.
	again := ""
	for _, key := range strings.Split(control, ",") {
		if strings.HasPrefix(key, "a=") || strings.HasPrefix(key, "q=") {
			again += key + ","
		}
	}
	encoded := base64.StdEncoding.EncodeToString(payload)
	var b strings.Builder
	for first := true; first || len(encoded) > 0; first = false {
		chunk := encoded
		if len(chunk) > graphicsChunk {
			chunk = chunk[:graphicsChunk]
		}
		encoded = encoded[len(chunk):]
		more := "0"
		if len(encoded) > 0 {
			more = "1"
		}
		b.WriteString("\x1b_G")
		if first {
			b.WriteString(control)
			if len(encoded) > 0 {
				b.WriteString(",m=1")
			}
		} else {
			b.WriteString(again + "m=" + more)
		}
		if chunk != "" {
			b.WriteString(";" + chunk)
		}
		b.WriteString("\x1b\\")
	}
	_, err := io.WriteString(s.out, b.String())
	return err
}

// RequestColors asks the terminal for colours: a palette index, or one of the input.Slot values.
func (s *Screen) RequestColors(slots ...int) error {
	var b strings.Builder
	for _, slot := range slots {
		switch {
		case slot >= 0 && slot <= 255:
			b.WriteString("\x1b]4;" + strconv.Itoa(slot) + ";?\x1b\\")
		case slot >= input.SlotCursor && slot <= input.SlotForeground:
			b.WriteString("\x1b]" + strconv.Itoa(9-slot) + ";?\x1b\\")
		}
	}
	if b.Len() == 0 {
		return nil
	}
	b.WriteString(attributes)
	_, err := io.WriteString(s.out, b.String())
	return err
}

// Draw puts a frame on screen.
func (s *Screen) Draw(frame *cell.Buffer) error {
	s.b.Reset()
	s.b.WriteString(syncOn)
	s.last = frame
	if s.opts.Inline {
		s.inline(frame)
	} else {
		s.full(frame)
	}
	s.b.WriteString(syncOff)
	_, err := io.WriteString(s.out, s.b.String())
	return err
}

func (s *Screen) moveTo(x, y int) {
	s.b.WriteString("\x1b[")
	s.b.WriteString(strconv.Itoa(y + 1))
	s.b.WriteByte(';')
	s.b.WriteString(strconv.Itoa(x + 1))
	s.b.WriteByte('H')
}

// full draws on the alternate screen, where every cell has a fixed address.
func (s *Screen) full(frame *cell.Buffer) {
	repaint := s.prev == nil || s.prev.W != frame.W || s.prev.H != frame.H ||
		!slices.Equal(s.prev.Placements, frame.Placements)
	if repaint {
		// An image is not a cell, so a change to the images redraws the whole screen under them.
		s.b.WriteString(s.clears())
		s.b.WriteString("\x1b[2J")
	}
	for y := range frame.H {
		if repaint {
			if used := frame.Used(y); used > 0 {
				s.moveTo(0, y)
				frame.WriteRowPlaced(&s.b, y, 0, used, s.opts.Profile)
			}
			continue
		}
		s.changed(frame, y)
	}
	if repaint {
		for _, p := range frame.Placements {
			s.moveTo(p.X, p.Y)
			s.b.WriteString(p.Seq)
		}
	}
	s.prev = frame
}

// changed rewrites the cells of row y that differ from the frame on screen.
func (s *Screen) changed(frame *cell.Buffer, y int) {
	for x := 0; x < frame.W; x++ {
		if frame.At(x, y) == s.prev.At(x, y) {
			continue
		}
		start, end, same := x, x+1, 0
		for end < frame.W && same < gapLimit {
			if frame.At(end, y) == s.prev.At(end, y) {
				same++
			} else {
				same = 0
			}
			end++
		}
		end -= same
		// A rewrite never starts on the second half of a wide glyph.
		for start > 0 && frame.At(start, y).Width == 0 {
			start--
		}
		s.moveTo(start, y)
		frame.WriteRowPlaced(&s.b, y, start, end, s.opts.Profile)
		x = end
	}
}

// inline draws a region in place. The cursor rests on the region's first row between draws, at the left edge.
func (s *Screen) inline(frame *cell.Buffer) {
	same := s.prev != nil && s.prev.W == frame.W
	for y := range frame.H {
		if y > 0 {
			if y < s.drawn {
				s.b.WriteString("\x1b[1B\r")
			} else {
				// A new line at the bottom of the terminal scrolls, which is how the region makes room for itself.
				s.b.WriteString("\r\n")
			}
		}
		if same && y < s.drawn && y < s.prev.H && s.rowSame(frame, y) {
			continue
		}
		used := frame.Used(y)
		frame.WriteRowPlaced(&s.b, y, 0, used, s.opts.Profile)
		// A row that fills the width leaves nothing to erase, and an erase there would take its last cell.
		if used < frame.W {
			s.b.WriteString("\x1b[K")
		}
	}
	if s.drawn > frame.H {
		// The region got shorter, so the rows it no longer takes go blank.
		if frame.H > 0 {
			s.b.WriteString("\x1b[1B\r\x1b[J\x1b[1A")
		} else {
			s.b.WriteString("\r\x1b[J")
		}
	}
	if frame.H > 1 {
		s.b.WriteString("\x1b[" + strconv.Itoa(frame.H-1) + "A")
	}
	s.b.WriteByte('\r')
	if s.prev == nil || !slices.Equal(s.prev.Placements, frame.Placements) {
		s.b.WriteString(s.clears())
		for _, p := range frame.Placements {
			s.b.WriteString("\x1b7")
			if p.Y > 0 {
				s.b.WriteString("\x1b[" + strconv.Itoa(p.Y) + "B")
			}
			s.b.WriteString("\x1b[" + strconv.Itoa(p.X+1) + "G" + p.Seq + "\x1b8")
		}
	}
	s.drawn = frame.H
	s.prev = frame
}

func (s *Screen) rowSame(frame *cell.Buffer, y int) bool {
	for x := range frame.W {
		if frame.At(x, y) != s.prev.At(x, y) {
			return false
		}
	}
	return true
}

// Print writes lines above an inline region: it takes the region off, writes the lines where it was, and draws the
// region again below them. The lines scroll into the terminal's own history like any other output.
func (s *Screen) Print(lines []string) error {
	if len(lines) == 0 {
		return nil
	}
	s.b.Reset()
	s.b.WriteString(syncOn)
	s.b.WriteString("\r\x1b[J")
	for _, line := range lines {
		s.b.WriteString(line)
		// A line that left a style on must not colour the region below it.
		if s.opts.Profile != cell.Plain {
			s.b.WriteString("\x1b[m")
		}
		s.b.WriteString("\r\n")
	}
	s.prev, s.drawn = nil, 0
	if s.last != nil {
		s.inline(s.last)
	}
	s.b.WriteString(syncOff)
	_, err := io.WriteString(s.out, s.b.String())
	return err
}
