# The program

A `tml.Program` runs a view on a terminal. It owns raw mode, the input, the loop and the screen. The host owns the state.

```go
type App interface {
    Props() tml.Props
    Update(p *tml.Program, msg tml.Msg) bool
}

err := tml.Run(view, app)
```

`Props` is what the view draws from. The program reads it before every frame. An app never renders anything itself. `Update` takes one message on the program's own goroutine, and reports whether it consumed it.

## What arrives

```text
tml.Resize   the screen's size: one before the first frame, one for each change
tml.Key      one key press:        key.String() is "a", "A", "enter", "ctrl+c", "shift+tab", "space"
tml.Mouse    one pointer event:    press, release, motion, a wheel notch or a measured scroll, at a cell
tml.Paste    pasted text, as one value
tml.Event    what the focus ring made of an input value: Activated, FocusMoved, Scrolled, Changed, Menu
tml.RepaintMsg  the inspector asking for a new frame
anything     whatever the host sent with p.Send
```

A program whose options ask for them also delivers what the terminal says about itself:

```text
tml.Focus           the terminal window gained or lost the focus
tml.Scheme          the terminal shows a dark or a light colour scheme, now and after each change
tml.ColorReport     one colour of the terminal, in answer to p.RequestColors
tml.ClipboardReport what the system clipboard holds, in answer to p.RequestClipboard
tml.ModeReport      whether the terminal measures text by grapheme cluster (tml.GraphemeMode)
tml.KeyboardReport  the kitty keyboard flags the terminal has on
```

With `ProgramOptions.Keyboard` set, a `tml.Key` can be a release or a repeat (`key.Action`), or a key that only modifies another (`key.Modifier()`). Those go to the app alone. The focus ring acts on a press.

An input value goes to the app first. `Update` returns true to keep it, and the focus ring then never sees it. A value the app leaves alone goes to the ring, and each `tml.Event` the ring reports comes back through `Update`. That order is what lets a host keep a hotkey for itself and still leave typing to the field that has the focus.

A ctrl+c that neither the app nor the ring took ends the program with `tml.ErrInterrupted`. A host cannot leave its user without a way out by forgetting a key.

## What a host sends

```go
p.Send(msg)                   // from any goroutine
p.Go(func() tml.Msg { ... })  // run work off the loop; what it returns is sent
p.After(time.Second, msg)     // once
p.Every(time.Second, msg)     // until the program ends, or until the returned function is called
p.Quit()
p.SetView(view)               // put a reloaded document on screen
p.Copy(text)                  // set the system clipboard, with OSC 52
p.SetTitle(text)              // name the terminal's window, with OSC 2; the old name comes back at the end
p.SetDir(host, path)          // tell the terminal the working directory, with OSC 7
p.Notify(title, body)         // ask for a desktop notification, with OSC 9 or OSC 777
p.SetProgress(state, percent) // show progress on the terminal's window, with OSC 9;4
p.Bell()                      // ring the terminal's bell
p.SetPointer(shape)           // set the mouse pointer's shape, with OSC 22; the terminal's own comes back at the end
p.Graphics(control, payload)  // send one kitty graphics command, for an image the host draws as placeholder cells
p.SetKeyboard(flags)          // change the kitty keyboard flags, for a program that asked for any
p.RequestColors(slots...)     // ask for colours; each answer is a tml.ColorReport
p.RequestClipboard()          // ask what the clipboard holds, with OSC 52; the answer is a tml.ClipboardReport
p.Unchanged()                 // inside Update: this message changed nothing, so paint no frame
```

`Copy` writes between a pair of frames, not inside one. A terminal that does not take a later OSC ignores the sequence, and nothing reports that back. A host says what it copied on screen.

There is no command value to return from `Update`. Work that takes time runs on a goroutine and sends its result.

## The clock

The program steps the view's animations by itself. Its clock runs at `ProgramOptions.Interval` while something on screen moves, and stops when nothing does. An idle program writes nothing and wakes for nothing. A host needs a timer only for state of its own.

## Frames

After each batch of messages the program lays the view out at the screen's size and paints it. The screen writer keeps the last frame and writes only the cells that changed, inside one synchronized update. A burst of input is one frame. Each input of a burst is still resolved against the state the one before it left. The program lays the view out again from `Props` before it routes the next key, pointer event or paste. It writes nothing to the terminal until the batch ends.

This happens when an earlier message of the batch changed something. Keys typed in one read all reach a `Textbox`, and a click after a key lands on the layout the key produced. See docs/renderer.md.

`Update` calls `p.Unchanged()` when the message it handles changed nothing on screen, and the program paints no frame for that message. A host that passes most keys. On to something else, such as a terminal inside the view, uses it to keep a key from costing a layout. The call speaks for one call of `Update`. An input value that the app leaves to the focus ring always paints, and so do `tml.Resize` and `tml.RepaintMsg`.

A frame that fails to draw ends the program with that error, once the terminal is restored. A program that keeps its last good frame looks like one that stopped.

## Options

```go
tml.ProgramOptions{
    Input     io.Reader             // nil is os.Stdin
    NoInput   bool                  // read nothing; the terminal stays out of raw mode
    Output    io.Writer             // nil is os.Stdout
    Inline    bool                  // draw in place below the prompt, as tall as the content
    MaxHeight int                   // cap on an inline program's rows
    NoMouse   bool                  // leave the pointer to the terminal
    Interval  time.Duration         // the animation step
    Poll      bool                  // repaint on every interval
    Width, Height int               // a fixed size; zero follows the terminal
    Env       func(string) string   // the environment that says what the terminal shows
    TooltipDelay time.Duration      // the rest before a tooltip shows; zero is one second, negative is never
    Keyboard  int                   // kitty keyboard flags to ask for: the term.Keys values
    Focus     bool                  // deliver tml.Focus
    Graphemes bool                  // turn on the measure by grapheme cluster, and deliver its tml.ModeReport
    Scheme    bool                  // deliver tml.Scheme
}
```

The last four are a conversation with the terminal, so a program with no input has none of them. A program that ends waits a moment for an answer still on its way. An answer that came later is typed into the shell.

A program with the pointer asks for measured scrolls, which is mode 5523 of the kitty terminal. A terminal with that mode sends a `tml.Mouse` whose action is `Scroll`. Its `Rows` and `Cols` are the cells the content moves, at the rate the system scrolls content outside a terminal. A touchpad moves the content with the fingers, pixel for pixel, so it sends parts of a cell. A wheel notch is the cells the terminal says it moves its own content. `UI` adds the parts up and reports each whole row as a `Scrolled` event.

A terminal without the mode sends `Wheel` notches as before.

The program asks only where the terminal says how many pixels a cell has.

The program shows a control's `tooltip` once the pointer rests on the control for `TooltipDelay`. It does this for an app that keeps the pointer values for itself too. See docs/widgets.md §Tooltips.

An inline program is what `tml.Live` is built on. Lines printed with `p.Println` go above it and stay in the scrollback. See docs/live.md.

The colour profile follows the terminal. A stream that is not a terminal gets no styling at all.

## Leaving

`Run` returns nil after `Quit`, `tml.ErrInterrupted` after an interrupt, or the error a frame failed with. The terminal goes back however the loop ends. A panic in the app included: the alternate screen, raw mode, the cursor and the reports the program asked for.

## A loop of your own

`View.Render` and `View.Draw` still paint one frame for a host that wants no program: a test, a snapshot, a document. `view.UI().Update(msg)` is the focus ring by hand. The inspector reads such a host and cannot drive it. See docs/inspector.md.
