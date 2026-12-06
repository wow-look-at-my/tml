// decode.go holds Decoder.

package term

import (
	"encoding/base64"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/wow-look-at-my/tml/input"
)

// Decoder turns the bytes a terminal sends into input values.
type Decoder struct {
	pending []byte
	// paste holds the text of a bracketed paste while it is still arriving.
	paste   strings.Builder
	pasting bool
	// CellWidth and CellHeight are the size of a cell in pixels.
	CellWidth, CellHeight int
}

const (
	esc      = 0x1b
	pasteEnd = "\x1b[201~"
)

// Feed takes the next bytes and returns every value they complete: input.Key,
// input.Mouse, input.Paste or input.Focus.
func (d *Decoder) Feed(p []byte) []any {
	d.pending = append(d.pending, p...)
	return d.drain(false)
}

// Pending reports whether the decoder holds bytes it could not read yet.
func (d *Decoder) Pending() bool { return len(d.pending) > 0 }

// Flush reads what is left as it stands. A lone ESC is then the escape key.
func (d *Decoder) Flush() []any { return d.drain(true) }

func (d *Decoder) drain(final bool) []any {
	var out []any
	for len(d.pending) > 0 {
		if d.pasting {
			if !d.readPaste(&out) {
				break
			}
			continue
		}
		value, used := d.next(d.pending, final)
		if used == 0 {
			break
		}
		d.pending = d.pending[used:]
		if value != nil {
			out = append(out, value)
		}
	}
	if len(d.pending) == 0 {
		d.pending = nil
	}
	return out
}

// readPaste moves pasted bytes into the paste, and ends it at the closing sequence. It reports false when the bytes
// held so far could still be the start of that sequence.
func (d *Decoder) readPaste(out *[]any) bool {
	text := string(d.pending)
	if end := strings.Index(text, pasteEnd); end >= 0 {
		d.paste.WriteString(text[:end])
		d.pending = d.pending[end+len(pasteEnd):]
		*out = append(*out, input.Paste{Text: d.paste.String()})
		d.paste.Reset()
		d.pasting = false
		return true
	}
	// Keep back a tail that could be the first bytes of the closing sequence.
	keep := 0
	for n := min(len(pasteEnd)-1, len(text)); n > 0; n-- {
		if strings.HasPrefix(pasteEnd, text[len(text)-n:]) {
			keep = n
			break
		}
	}
	d.paste.WriteString(text[:len(text)-keep])
	d.pending = d.pending[len(text)-keep:]
	return false
}

// next reads one value from the front of p. It reports how many bytes the value took, and zero when p ends inside
// a sequence. A nil value with bytes used is a sequence that means nothing here.
func (d *Decoder) next(p []byte, final bool) (any, int) {
	b := p[0]
	switch {
	case b == esc:
		return d.escape(p, final)
	case b == 0:
		return input.Key{Code: input.KeySpace, Mod: input.Ctrl}, 1
	case b == '\r':
		return input.Key{Code: input.KeyEnter}, 1
	case b == '\t':
		return input.Key{Code: input.KeyTab}, 1
	case b == 0x7f:
		return input.Key{Code: input.KeyBackspace}, 1
	case b < 0x1b:
		return input.Key{Code: rune('a' + b - 1), Mod: input.Ctrl}, 1
	case b < 0x20:
		return input.Key{Code: rune('\\' + b - 0x1c), Mod: input.Ctrl}, 1
	}
	if !utf8.FullRune(p) && !final {
		return nil, 0
	}
	r, size := utf8.DecodeRune(p)
	if r == utf8.RuneError && size <= 1 {
		return nil, 1
	}
	return typed(r), size
}

// typed is the key for a character the terminal sent as text.
func typed(r rune) input.Key {
	key := input.Key{Code: r, Text: string(r)}
	if unicode.IsUpper(r) {
		key.Code = unicode.ToLower(r)
		key.Mod = input.Shift
	}
	return key
}

func (d *Decoder) escape(p []byte, final bool) (any, int) {
	if len(p) == 1 {
		if final {
			return input.Key{Code: input.KeyEscape}, 1
		}
		return nil, 0
	}
	switch p[1] {
	case '[':
		return d.csi(p, final)
	case 'O':
		if len(p) < 3 {
			if final {
				return input.Key{Code: 'o', Mod: input.Alt | input.Shift}, 2
			}
			return nil, 0
		}
		if key, ok := finalKeys[p[2]]; ok {
			return input.Key{Code: key}, 3
		}
		return nil, 3
	case ']', 'P', '_', '^', 'X':
		// A string the terminal sent in answer to a query.
		for i := 2; i < len(p); i++ {
			if p[i] == 0x07 {
				return stringReport(p[1], string(p[2:i])), i + 1
			}
			if p[i] == esc && i+1 < len(p) && p[i+1] == '\\' {
				return stringReport(p[1], string(p[2:i])), i + 2
			}
		}
		if final {
			return nil, len(p)
		}
		return nil, 0
	case esc:
		return input.Key{Code: input.KeyEscape}, 1
	}
	// ESC and then a key is that key with alt held.
	value, used := d.next(p[1:], final)
	if used == 0 {
		return nil, 0
	}
	if key, ok := value.(input.Key); ok {
		key.Mod |= input.Alt
		key.Text = ""
		return key, used + 1
	}
	return value, used + 1
}

// finalKeys are the keys a CSI or SS3 sequence names by its last byte.
var finalKeys = map[byte]rune{
	'A': input.KeyUp, 'B': input.KeyDown, 'C': input.KeyRight, 'D': input.KeyLeft,
	'H': input.KeyHome, 'F': input.KeyEnd,
	'P': input.KeyF1, 'Q': input.KeyF2, 'R': input.KeyF3, 'S': input.KeyF4,
}

// tildeKeys are the keys a CSI sequence that ends in a tilde names by its first number.
var tildeKeys = map[int]rune{
	1: input.KeyHome, 2: input.KeyInsert, 3: input.KeyDelete, 4: input.KeyEnd,
	5: input.KeyPgUp, 6: input.KeyPgDown, 7: input.KeyHome, 8: input.KeyEnd,
	11: input.KeyF1, 12: input.KeyF2, 13: input.KeyF3, 14: input.KeyF4, 15: input.KeyF5,
	17: input.KeyF6, 18: input.KeyF7, 19: input.KeyF8, 20: input.KeyF9, 21: input.KeyF10,
	23: input.KeyF11, 24: input.KeyF12,
}

func (d *Decoder) csi(p []byte, final bool) (any, int) {
	end := 2
	for end < len(p) && (p[end] < 0x40 || p[end] > 0x7e) {
		end++
	}
	if end >= len(p) {
		if final {
			return nil, len(p)
		}
		return nil, 0
	}
	body, last, used := string(p[2:end]), p[end], end+1

	if strings.HasPrefix(body, "<") && (last == 'M' || last == 'm') {
		return mouse(body[1:], last == 'm'), used
	}
	if strings.HasPrefix(body, ">") && last == 'M' {
		return d.detailed(body[1:]), used
	}
	if strings.ContainsAny(body, "?>=$") {
		return report(body, last), used
	}
	fields := subfields(body)
	param := func(i, deflt int) int {
		if i < len(fields) && len(fields[i]) > 0 && fields[i][0] > 0 {
			return fields[i][0]
		}
		return deflt
	}
	sub := func(i, j int) int {
		if i < len(fields) && j < len(fields[i]) {
			return fields[i][j]
		}
		return 0
	}
	mod := modifiers(param(1, 1))
	// The kitty form puts what the key did after the modifiers.
	action := []input.Action{input.Press, input.Press, input.Repeat, input.Release}[min(max(sub(1, 1), 0), 3)]
	named := func(code rune) any { return input.Key{Code: code, Mod: mod, Action: action} }

	switch last {
	case '~':
		switch param(0, 0) {
		case 200:
			d.pasting = true
			return nil, used
		case 27:
			// The xterm form for a modified key: the modifiers, then the character.
			return character(input.Key{Code: rune(param(2, 0)), Mod: mod}, nil), used
		}
		if key, ok := tildeKeys[param(0, 0)]; ok {
			return named(key), used
		}
	case 'u':
		key := input.Key{Code: rune(param(0, 0)), Mod: mod, Action: action, Shifted: rune(sub(0, 1)), Base: rune(sub(0, 2))}
		var text []int
		if len(fields) > 2 {
			text = fields[2]
		}
		return character(key, text), used
	case 'Z':
		return input.Key{Code: input.KeyTab, Mod: input.Shift}, used
	case 'I':
		return input.Focus{Gained: true}, used
	case 'O':
		return input.Focus{Gained: false}, used
	default:
		// F3 shares its last byte with a cursor position report, which always carries a column.
		if last == 'R' && len(fields) > 1 && param(0, 0) != 1 {
			return nil, used
		}
		if key, ok := finalKeys[last]; ok {
			return named(key), used
		}
	}
	return nil, used
}

// schemeReport is the status report that carries the terminal's colour scheme.
const schemeReport = 997

// report reads an answer the terminal sent to a question: a mode, its colour scheme, its key reports, or itself.
func report(body string, last byte) any {
	private := strings.HasPrefix(body, "?")
	params := numbers(strings.TrimRight(strings.TrimLeft(body, "?>="), "$"))
	switch {
	case private && last == 'y' && strings.HasSuffix(body, "$") && len(params) == 2:
		return input.ModeReport{Mode: params[0], State: params[1]}
	case private && last == 'n' && len(params) == 2 && params[0] == schemeReport:
		return input.Scheme{Dark: params[1] == 1}
	case private && last == 'u' && len(params) == 1:
		return input.Keyboard{Flags: params[0]}
	case private && last == 'c':
		return input.Attributes{}
	}
	return nil
}

// stringReport reads a string the terminal sent: a colour, or what its clipboard holds.
func stringReport(kind byte, body string) any {
	if kind != ']' {
		return nil
	}
	code, rest, _ := strings.Cut(body, ";")
	slot := 0
	switch code {
	case "52":
		// The selection it names, then the text in base64.
		_, data, ok := strings.Cut(rest, ";")
		text, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(data, "="))
		if !ok || err != nil {
			return nil
		}
		return input.Clipboard{Text: string(text)}
	case "4":
		index, spec, ok := strings.Cut(rest, ";")
		n, err := strconv.Atoi(index)
		if !ok || err != nil || n < 0 || n > 255 {
			return nil
		}
		slot, rest = n, spec
	case "10":
		slot = input.SlotForeground
	case "11":
		slot = input.SlotBackground
	case "12":
		slot = input.SlotCursor
	default:
		return nil
	}
	r, g, b, ok := colorSpec(rest)
	if !ok {
		return nil
	}
	return input.ColorReport{Slot: slot, R: r, G: g, B: b}
}

// colorSpec reads the rgb form a terminal answers a colour question in. Each channel has from one to hex digits.
func colorSpec(spec string) (r, g, b uint8, ok bool) {
	spec, found := strings.CutPrefix(spec, "rgb:")
	channels := strings.Split(spec, "/")
	if !found || len(channels) != 3 {
		return 0, 0, 0, false
	}
	var out [3]uint8
	for i, channel := range channels {
		v, err := strconv.ParseUint(channel, 16, 16)
		if err != nil || len(channel) == 0 || len(channel) > 4 {
			return 0, 0, 0, false
		}
		// The digits are a fraction of the largest value they can spell.
		out[i] = uint8(v * 255 / (1<<(4*len(channel)) - 1))
	}
	return out[0], out[1], out[2], true
}

// keypad maps the codes the kitty form gives the keypad to the keys they stand for.
var keypad = map[rune]rune{
	57409: '.', 57410: '/', 57411: '*', 57412: '-', 57413: '+', 57414: input.KeyEnter, 57415: '=', 57416: ',',
	57417: input.KeyLeft, 57418: input.KeyRight, 57419: input.KeyUp, 57420: input.KeyDown,
	57421: input.KeyPgUp, 57422: input.KeyPgDown, 57423: input.KeyHome, 57424: input.KeyEnd,
	57425: input.KeyInsert, 57426: input.KeyDelete,
}

// The codes of the digits of the keypad.
const (
	keypadZero = 57399
	keypadNine = 57408
)

// character is a key the terminal named by code point, with its modifiers. It types its character when the
// modifiers leave it a character.
func character(key input.Key, text []int) any {
	if key.Code == 0 && len(text) == 0 {
		return nil
	}
	if key.Code >= keypadZero && key.Code <= keypadNine {
		key.Code = '0' + key.Code - keypadZero
	} else if code, ok := keypad[key.Code]; ok {
		key.Code = code
	}
	if key.Action == input.Release {
		return key
	}
	if len(text) > 0 {
		// The terminal said what the press types.
		var b strings.Builder
		for _, r := range text {
			b.WriteRune(rune(r))
		}
		key.Text = b.String()
		return key
	}
	switch key.Code {
	case input.KeyEnter, input.KeyTab, input.KeyEscape, input.KeyBackspace:
	default:
		if key.Mod&^input.Shift == 0 && unicode.IsPrint(key.Code) {
			key.Text = string(key.Code)
			if key.Mod&input.Shift != 0 {
				key.Text = strings.ToUpper(key.Text)
				if key.Shifted != 0 {
					key.Text = string(key.Shifted)
				}
			}
		}
	}
	return key
}

// subfields reads the parameters of a sequence, each with the sub-parameters its colons divide it into.
func subfields(body string) [][]int {
	if body == "" {
		return nil
	}
	fields := strings.Split(body, ";")
	out := make([][]int, len(fields))
	for i, field := range fields {
		for _, part := range strings.Split(field, ":") {
			n, _ := strconv.Atoi(part)
			out[i] = append(out[i], n)
		}
	}
	return out
}

// modifiers reads the modifier parameter of a sequence, which is one more than a bit set.
func modifiers(param int) input.Mod {
	bits := param - 1
	var mod input.Mod
	if bits&1 != 0 {
		mod |= input.Shift
	}
	if bits&2 != 0 {
		mod |= input.Alt
	}
	if bits&4 != 0 {
		mod |= input.Ctrl
	}
	if bits&8 != 0 {
		mod |= input.Meta
	}
	return mod
}

// numbers reads the parameters of a sequence. A sub-parameter after a colon is dropped.
func numbers(body string) []int {
	if body == "" {
		return nil
	}
	fields := strings.Split(body, ";")
	out := make([]int, len(fields))
	for i, field := range fields {
		field, _, _ = strings.Cut(field, ":")
		out[i], _ = strconv.Atoi(field)
	}
	return out
}

// The kinds of a detailed pointer report, and the units of its scroll distance.
const (
	detailPress   = 1
	detailRelease = 2
	detailMotion  = 3
	detailScroll  = 4

	unitClick = 1
	unitPixel = 2
	// clickParts is the parts a terminal divides one notch of a wheel into.
	clickParts = 120
	// defaultNotchCells is the cells one notch moves where the terminal does not say.
	defaultNotchCells = 3
)

// detailed reads a pointer report of the kind. The kind, the cell, the pixel, the held buttons, the modifiers and
// the time, then what the kind adds. A scroll adds its distance, with the unit that distance is in.
func (d *Decoder) detailed(body string) any {
	fields := subfields(body)
	if len(fields) < 8 {
		return nil
	}
	first := func(i int) int {
		if i < len(fields) {
			return fields[i][0]
		}
		return 0
	}
	// A negative number is its size, then a one after a colon.
	signed := func(i int) float64 {
		if i < len(fields) && len(fields[i]) > 1 && fields[i][1] == 1 {
			return -float64(fields[i][0])
		}
		return float64(first(i))
	}
	event := input.Mouse{X: first(1) - 1, Y: first(2) - 1, Mod: modifiers(first(6))}
	button := func(n int) input.Button {
		if n >= 1 && n <= 3 {
			return []input.Button{input.ButtonLeft, input.ButtonMiddle, input.ButtonRight}[n-1]
		}
		return input.ButtonNone
	}
	switch first(0) {
	case detailPress, detailRelease:
		event.Button = button(first(8))
		if event.Button == input.ButtonNone {
			return nil
		}
		event.Action = input.Press
		if first(0) == detailRelease {
			event.Action = input.Release
		}
	case detailMotion:
		event.Action = input.Motion
		for n := 1; n <= 3 && event.Button == input.ButtonNone; n++ {
			if first(5)&(1<<(n-1)) != 0 {
				event.Button = button(n)
			}
		}
	case detailScroll:
		event.Action = input.Scroll
		switch first(10) {
		case unitClick:
			// The terminal names the cells it moves its own content for one notch, in thousandths.
			cells := float64(defaultNotchCells)
			if len(fields[10]) > 1 && fields[10][1] > 0 {
				cells = float64(fields[10][1]) / 1000
			}
			event.Cols, event.Rows = signed(8)/clickParts*cells, signed(9)/clickParts*cells
		case unitPixel:
			if d.CellWidth <= 0 || d.CellHeight <= 0 {
				return nil
			}
			event.Cols, event.Rows = signed(8)/float64(d.CellWidth), signed(9)/float64(d.CellHeight)
		default:
			return nil
		}
		// A report of a gesture that starts or ends carries no distance.
		if event.Rows == 0 && event.Cols == 0 {
			return nil
		}
	default:
		return nil
	}
	return event
}

// mouse reads an SGR pointer report: the button bits, then the cell, counted from one.
func mouse(body string, release bool) any {
	params := numbers(body)
	if len(params) < 3 {
		return nil
	}
	bits := params[0]
	event := input.Mouse{X: params[1] - 1, Y: params[2] - 1}
	if bits&4 != 0 {
		event.Mod |= input.Shift
	}
	if bits&8 != 0 {
		event.Mod |= input.Alt
	}
	if bits&16 != 0 {
		event.Mod |= input.Ctrl
	}
	button := bits & 3
	switch {
	case bits&64 != 0:
		event.Action = input.Wheel
		event.Button = []input.Button{input.WheelUp, input.WheelDown, input.WheelLeft, input.WheelRight}[button]
		return event
	case bits&32 != 0:
		event.Action = input.Motion
	case release:
		event.Action = input.Release
	default:
		event.Action = input.Press
	}
	event.Button = []input.Button{input.ButtonLeft, input.ButtonMiddle, input.ButtonRight, input.ButtonNone}[button]
	return event
}
