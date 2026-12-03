# Widgets

TML's language is layout. Everything else on screen is a widget, and widgets come from a registry. Default registers the library in `widgets/`. A template can therefore use `<Button>` with no setup. A host that binds its own `Button` wins the name, and `Options{Bare: true}` drops the library fully.

The split is that **widgets draw and panels solve constraints**. A widget is handed a canvas of the size layout settled on, and draws on it. That is the whole contract, and every widget below goes through it -- including the ones that wrap children.

## Interaction

Attributes work on any element:

- `id` names it. An id is how focus survives from one frame to the next. It is also how the host tells one control from another. Elements sharing an id is an error where it is written.
- `action` is the string the element reports when it is activated. The host matches on it, so its `Update` never learns where anything ended up.
- `tooltip` is the text the element shows when the pointer rests on it. See [Tooltips](#tooltips).

```go
func (m *model) Update(p *tml.Program, msg tml.Msg) bool {
    if event, ok := msg.(tml.Event); ok {
        switch event.Kind {
        case tml.Activated:
            m.act(event.Action)
        case tml.Changed:
            m.fields[event.ID] = field{value: event.Value, cursor: event.Cursor}
        case tml.Scrolled:
            m.scroll(event.ID, event.Delta)
        }
    }
    return false
}
```

The program gives every input value to the app first. A value the app does not consume goes to the focus ring, and what the ring makes of it comes back as events. Tab and the arrows move the ring, enter and space activate, and the pointer hovers, clicks and scrolls. Replace the bindings with `view.UI().SetKeyMap(...)` when the host wants a key back. A host with a loop of its own calls `view.UI().Update(msg)` itself.

A focused `Textbox` takes keys before the ring does. It edits its value and holds nothing. Enter, tab and the vertical arrows are not the field's, so they still reach the ring. A pasted text arrives the same way, as one edit.

By default, the pointer is reported, motion included, because hover is part of how a control draws. `ProgramOptions{NoMouse: true}` leaves the pointer to the terminal, so the user selects text with it.

A control is reachable ways. The two are not the same set:

- the **focus ring** is the widgets that take focus. Tab steps through them, in document order.
- the **pointer** reaches those plus anything else carrying an id, which is how the wheel finds a `Scrollbox` that is not a tab stop.

A disabled control is in neither. The frame's geometry leaves it out fully. A click where it is drawn does nothing at all.

One widget can draw many things — a list's rows, a table's columns — and the ring still sees one element. A pointer event carries `X` and `Y` in cells from that element's own corner, which is how the host tells them apart. Both are `-1` when the keyboard did it.

```go
if event.ID == "services" && event.Y >= 0 {
    m.selected = event.Y
}
```

A widget that knows its own parts names them, and the name arrives as `event.Part`. A `Table` answers `header:N` over the heading of column N and `row:N` over data row N. A `List` answers `item:N`. A widget gets this by implementing `widget.Parted`. The point it is asked about is measured from the widget's whole box. A table scrolled halfway out of its viewport still names the right row.

`event.Mod` carries the modifier keys held with the pointer, so ctrl+click and shift+click reach the host.

A right click raises `tml.Menu` on the element under the pointer. It moves neither the focus nor the press, and its release is no click. A host opens its context menu there: a `<Menu>` on a `Canvas`, placed at `Canvas.x` and `Canvas.y`. See [Controls](#controls).

The left button on a `Scrollbox`'s scrollbar holds it. A press on the thumb holds it where it was pressed, and a press on the track jumps the thumb under the pointer. While the button is held, moving the pointer reports `tml.Scrolled` with `Delta` set to the rows the content has to move. A host that scrolls on the wheel therefore scrolls on the bar with no new code. Releasing the button ends the drag, and is no click.

### Reading the frame back

`view.UI().Target(id)` is where an element ended up in the last frame: its rect, and for a scrolling region, how far it actually scrolled.

That last number matters because the host cannot work it out. How far a `Scrollbox`'s content runs depends on how the text inside it wrapped at the width the widget was given. "The bottom" is therefore known only once the frame exists. A host that follows a growing transcript asks to go further than there is, then reads back where that landed. Scrolling clamps to the content, in the drawing and in the geometry alike:

```go
m.offset = 1 << 20                                  // the end, wherever it is
...
if session, ok := m.view.UI().Target("session"); ok {
    m.offset = min(session.Scroll.Y+event.Delta, session.Scroll.MaxY)   // one notch off it
}
```

Focus is a rendering input, not something a widget stores. The engine hands each widget its `widget.State` before it measures. A control that grows on focus is therefore measured at the size it draws at.

## The library

Every widget also takes the style attributes. Anything a widget does not claim goes to the stylesheet, so `<Badge label="new" bg="#f00"/>` means both things at once.

### Containers

| Element | Attributes | Notes |
| --- | --- | --- |
| `Popup` | as `Border` | A dialog. Defaults to a rounded border and centres itself on a `Canvas`. |
| `Area` | none | A region the pointer reaches. It draws nothing and keeps no cell. |

**`Area` is how plain content answers the pointer.** Only a widget is a target, so a `Text` with an `id` is not one. Write the `id` and the `action` on an `Area` around it:

```xml
<Area id="save" action="save"><Text>Save</Text></Area>
```

**`Scrim` moves every colour inside it toward the theme's `fade`.** A glyph with no colour of its own starts from `fadeText`. `percent` is how far each colour moves, and `on="false"` leaves the content as it was drawn. Put it around everything but the part that has the user's attention, and that part stands out:

```xml
<Scrim on="{asking}"><Transcript/></Scrim>
<Dialog if="{asking}"/>
```

`lift="hover"` takes the scrim off while the pointer is over it. A widget with no `id` takes the hover of the element around it. A scrim inside an `Area` therefore lifts when the pointer is anywhere on that area:

```xml
<Area id="row">
	<Text>{name}</Text>
	<Scrim lift="hover"><Text>{detail}</Text></Scrim>
</Area>
```

**`Reveal` draws its content only while the pointer is on it.** Away from the pointer its cells go back to the fill behind them. It keeps its size in both states, so the text around it never moves when it shows. Like a scrim, it takes the hover of the element around it. A show inside an `Area` shows while the pointer is anywhere on that area. The host renders nothing for a pointer move.

`on="false"` shows the content always:

```xml
<Area id="row">
	<Text>{name}</Text>
	<Reveal on="{not running}"><Text>{time}</Text></Reveal>
</Area>
```

`Scrollbox` is where the pointer-only rule earns itself. It never takes focus, and its clipping is real. A control scrolled out of view is not in the frame's geometry. A click where it used to be finds nothing.

**`contentHeight` is for content too long to lay out.** A layout of the whole conversation, to show fifty rows of it, costs what the conversation costs, on every frame. Measured at 200x50, a transcript of 10 000 rows is 758 ms. One of 1 000 rows is 80 ms. A frame is 16 ms. Hand over the rows on screen instead and say how many there are altogether:

```xml
<Scrollbox id="transcript" offset="{scroll}" contentHeight="{lines}">
```

The same measurement windowed is **7.2 ms and flat**: 7.1 at many rows, 7.2 at 1 000, 7.5 at 10 000. The cost is now the viewport rather than the content. In this mode the children draw from the top, because the host already cut at the offset. `offset` remains the position. Both the scrollbar and the maximum reported through `UI().Target` describe the whole content, which is the only reason to be told its size. The slice is the host's.

It owns the content, so only it can say which rows the offset selects.

**A list of items windows through `tml.Window`, not through a count of the host's own.** A conversation is a list of messages, each a data template, and the host does not know how many rows the engine draws one in. `View.ItemHeight(template, item, width)` asks the engine: it measures one item and publishes nothing. A `Window` keeps the scroll position as an item and a row in it, the bottom row on screen. Its `Slice` names the items on screen and the offset that hides the rows above the window. `Position` reads that item and row back, and `Place` sets them.

A host that loads older items above the ones on screen adds their count to the item. The host places the window there, so the reader sees the same rows. The host hands those items over whole, with no `contentHeight`:

```go
s := win.Slice(list, rows)   // list reports each item's ItemHeight
props["items"] = records(s.First, s.Last)
props["offset"] = s.Offset
```

```xml
<Scrollbox offset="{offset}">
	<Stack itemsSource="{items}" itemTemplate="Message" width="*"/>
</Scrollbox>
```

The window stops at the first and the last screenful. It steps over an item of height zero, which is how a host hides one without removing it. It follows the end of the list until the user scrolls away, and again once the user scrolls back to the newest row. `Scroll(n, list, rows)` moves it, and `Follow` sends it to the end.

### Controls

A button's label is sugar for its `Content` slot, so anything can go inside one:

```xml
<Button id="save" action="save" variant="primary">
    <Button.Content>
        <Stack orientation="horizontal" gap="1">
            <Text>Save</Text>
            <Badge label="2"/>
        </Stack>
    </Button.Content>
</Button>
```

A `Menu` is a framed column of choices, for a context menu or a drop-down:

```xml
<Canvas>
    ...
    <Menu id="menu" action="menu" title="pane" items="{choices}" selected="{marked}"
        Canvas.x="{menuX}" Canvas.y="{menuY}" if="{menuOpen}"/>
</Canvas>
```

It is as wide as its longest line, the title included, up to `maxWidth`. A longer choice is cut with an ellipsis. A `Canvas` keeps it whole on screen: opened near an edge, it moves back inside. The host hands over the pointer's cell and nothing else. `selected` is the marked choice. The host owns it, as with a `List`.

The mark is the `accent` and `accentText` colours when the element gives them, else reversed video. A click reports `Activated` with `event.Part` set to `item:N`.

A menu with more choices than its canvas has rows shows a run of them. `first` is the choice on its first row. The host owns it, as it owns `selected`, and moves it on the wheel and to keep the marked choice in view. The menu holds a `first` past the end back, so its box stays full. An arrow on the border, `▲` or `▼`, says that choices are cut off on that side. `item:N` counts from the first choice of the menu, not from the first one shown.

`submenus` lists the choices that open a submenu, by number. Each one shows `>` in the last column. The menu draws the mark and nothing else: a submenu is one more `<Menu>`, placed with `Canvas.beside`.

A menu with submenus is a `tml.Cascade`. It keeps the open menus, their marks and their `first`, which a host otherwise keeps itself. The host builds the choices as a tree and hands the cascade its input:

```go
menu := tml.NewCascade(view.UI(), "menu", "app", []tml.MenuItem{
    {Label: "Window", Items: []tml.MenuItem{
        {Label: "New window", Action: "new-window"},
        {Label: "Close window", Action: "close-window"},
    }},
    {Label: "Keys", Action: "keys"},
}).At(x, y)

props["menus"] = menu.Levels()          // each frame
changed := menu.Hover(mouse.X, mouse.Y) // each pointer event; paint when it changed
picked, taken := menu.Activate(event)   // an Activated event
picked, taken = menu.Key(stroke)        // a key, by the name of its stroke
menu.Scroll(event)                      // a Scrolled event
```

The pointer on a choice marks it, and opens its submenu beside it. The first choice of the submenu is on the row of the choice that opened it. At the right edge of the canvas the submenu opens on the left. The arrows move the mark, right and enter open a submenu, and left closes it. `picked` is the choice the user chose: the host runs its `Action` and drops the cascade. A click on a choice with a submenu picks nothing.

`taken` is false for input that is not the menu's, such as escape, and the host decides what that does. Without `At`, the first menu is in the middle of its canvas.

The view draws one `<Menu>` for each record of `Levels`, on a canvas that is a layer over the rest:

```xml
<DataTemplate name="MenuLevel">
    <Property name="id" type="string" required="true"/>
    <Property name="title" type="string" default=""/>
    <Property name="items" type="string[]" default=""/>
    <Property name="submenus" type="string[]" default=""/>
    <Property name="selected" type="int" default="-1"/>
    <Property name="first" type="int" default="0"/>
    <Property name="x" type="int" default="0"/>
    <Property name="y" type="int" default="0"/>
    <Property name="anchor" type="string" default="topLeft"/>
    <Property name="beside" type="string" default=""/>
    <Template>
        <Menu id="{id}" action="menu" title="{title}" items="{items}" submenus="{submenus}"
            selected="{selected}" first="{first}"
            Canvas.x="{x}" Canvas.y="{y}" Canvas.anchor="{anchor}" Canvas.beside="{beside}"/>
    </Template>
</DataTemplate>

<Canvas>
    ...
    <Canvas itemsSource="{menus}" itemTemplate="MenuLevel"/>
</Canvas>
```

A `TextArea` is a text field of many lines. A `Textbox` turns the newlines of a paste into spaces. A `TextArea` keeps them, so a pasted key arrives as it was written:

```xml
<TextArea id="key" value="{key}" cursor="{keyCursor}" placeholder="paste a key" height="6"/>
```

| Attribute | Default | Notes |
| --- | --- | --- |
| `value` | empty | The text, newlines included. |
| `cursor` | `-1` | The caret, as an offset in runes into the whole value. A negative one is the end. |
| `placeholder` | empty | Drawn faint while the value is empty. |
| `disabled` | `false` | A disabled area takes no focus and no keys. |
| `password` | `false` | Draws a `•` for each rune and keeps the newlines. The value in an edit is still the plain text. |

It fills the width it is given. Its height is its line count, with a floor of a few lines. A line wider than the area is cut, not wrapped. The area shows the rows and the columns that keep the caret in view, worked out from `value`, `cursor` and its size on every frame. Like a `Textbox` it holds nothing: every edit reports `Changed` with the new `Value` and `Cursor`, and the host hands both back.

Typed text inserts at the caret, and so does a paste, whole. A carriage return in a paste becomes a newline. Enter inserts a newline. Backspace and delete join a pair of lines at a line edge. Left and right move by a rune across line ends. Up and down keep the column, clamped to the shorter line.

On the first line up is not taken, and on the last line down is not taken, so the focus ring moves on them. Home and end go to the edges of the line. Tab is not taken.

```go
case tml.Changed:
    if event.ID == "key" {
        m.key, m.keyCursor = event.Value, event.Cursor
    }
```

A `Tabs` is a row of labels with one of them selected:

```xml
<Tabs id="tabs" items="Controls,Data,Media" selected="{section}"/>
```

| Attribute | Default | Notes |
| --- | --- | --- |
| `items` | none | The labels, in order. |
| `selected` | `0` | The index of the selected label. The host owns it. |
| `disabled` | `false` | A disabled strip takes no focus and names no parts. |

The selected label is bold and underlined in the theme's `primary` colour, and reversed while the strip has the focus. A strip too narrow for its labels cuts the label at the edge and drops the rest. A click reports `Activated` with `event.Part` set to `tab:N`. While the strip has the focus, left and right report `Changed`: `Value` is the new index in decimal. `Cursor` is the same index as a number. Left at the first tab and right at the last are not taken, so the focus ring moves on them.

```go
case tml.Activated:
    if index, ok := strings.CutPrefix(event.Part, "tab:"); ok {
        m.section, _ = strconv.Atoi(index)
    }
case tml.Changed:
    if event.ID == "tabs" {
        m.section = event.Cursor
    }
```

### Data

Both take focus, and both leave the selection to the host. `selected` is a row index the model owns. Nothing in the widget can therefore disagree with what the program thinks is picked. A `Table` marks its row in place, as a reversed bar across every column, bold while the table focus. It uses no cursor gutter, because a row of columns has no single place to put one. The bar draws whether or not the table focus.

The row a keystroke acts on is the host's state. It stays picked while a filter box holds the ring. The header is not a row anyone can select, and `selected="-1"` marks nothing.

Which row a click landed on arrives the same way a `List`'s does, in the event's own coordinates. A borderless table draws its header and the rule under it first, so its rows start a couple of lines below. A bordered table adds its top border to that:

```go
if event.ID == "steps" && event.Y >= 0 {
    m.step = clamp(event.Y-2, 0, len(steps)-1)
}
```

That arithmetic holds only while a row is a line. A cell too wide for its column wraps by default and takes the next line with it. That puts every row below it out of step. `wrap="false"` cuts the cell instead, with an ellipsis to say so. A listing whose rows are clicked or scrolled to wants that:

```xml
<Table id="items" columns="DELETED,SIZE,ORIGINAL PATH" rows="{rows}" selected="{selected}" wrap="false"/>
```

A table takes every row, and the host never slices it. For a long listing, build a `widget.Rows` once when the data changes and pass `rows.Value()` in `Props` on every frame. The table then does the rest:

- It sizes each column from the widest cell over every row. The `Rows` measures that once, so a scroll never resizes a column.
- Inside a `Scrollbox` it draws only the rows on screen. A frame costs a screenful whatever the length. The header stays at the top while the rows scroll under it.
- `event.Part` names the row by its index in the whole listing, however far it scrolled.

```go
rows := widget.NewRows(cells) // [][]string, rebuilt when the data changes
props["rows"] = rows.Value()
```

```xml
<Scrollbox id="items" offset="{offset}" height="*">
    <Table id="rows" columns="{columns}" rows="{rows}" selected="{selected}" wrap="false"
        weights="2,1,1,3" fit="0,2"/>
</Scrollbox>
```

`weights` shares spare room among the columns in proportion, one number for each column. A column the list does not reach weighs one, and a weight of zero takes none. `fit` names the columns that keep their whole width longest when the table is too narrow, the most important first. The other columns give way first, widest first, and then the fit columns, the last named first. A plain list of delimited strings still works for a short table.

`tree` makes column 0 a tree. It takes one entry for each row, in row order, each `<depth>:<state>`. A malformed entry, or a count that does not match the rows, fails the element and names the entry and its row. Column 0 then draws an indent. This happens for each level of depth and then `▾` for an open row. This also happens `▸` for a closed one, or a blank for a leaf, then a space and the text.

The header has no prefix. The column is sized with the prefix, over every row, and the rows measure their cells once.

```xml
<Table id="steps" columns="step,when,state" rows="{steps}" tree="{tree}" wrap="false"/>
```

```go
props["tree"] = sema.StringValue("0:open,1:leaf,1:closed")
```

A point on the glyph of an open or closed row answers `toggle:N`, and the rest of the row answers `row:N`. N is the row's index in the whole listing, however far the table scrolled. A leaf never answers `toggle:`. The host owns which rows are open: it rebuilds the rows and the tree when a toggle arrives.

```go
if row, ok := strings.CutPrefix(event.Part, "toggle:"); ok {
    n, _ := strconv.Atoi(row)
    m.open[n] = !m.open[n]   // then rebuild rows and tree
}
```

### Display

| Element | Attributes | Notes |
| --- | --- | --- |
| `Spinner` | `kind`, `color` | It animates itself; see [Animation](#animation). |
| `Badge` | `label` | A padded chip. |

A `Rule` asks for one cell and stretches over the row or column its parent settled on. A vertical rule beside wrapped text is as tall as the text. Along a stack's own axis it takes the leftover, as `*` does. An explicit `width` or `height` wins.

A `Sparkline` is one row unless the element says otherwise. With a `height` it fills every row it is given: a bar fills whole cells from the bottom. A partial block is its top.

```xml
<Sparkline values="{load}" max="100" height="3" color="{theme.accent}"/>
```

`IconLabel` draws its `icon` through the same ladder as `Image`: see [images.md](images.md). The label takes the element's own colours, so a theme colour on the element is the name's colour:

```xml
<IconLabel icon="./anthropic.png" label="Anthropic" fg="{theme.accent}"/>
```

The icon is `iconWidth` cells wide and one row high, then `gap` blank cells. A row too narrow for both keeps the label and leaves the icon out. With no `icon`, or with `protocol="link"`, it is the label alone.

A `RichText` draws lines in several styles. A `Text` takes one style for the whole element. The host builds the lines as a `widget.Runs`, each line a list of `widget.Run`, and passes `runs.Value()` in `Props`:

```go
answer := widget.NewRuns([][]widget.Run{{
    {Text: "call "}, {Text: "frobnicate()", Style: "md.code"}, {Text: " first"},
}})
props["answer"] = answer.Value()
```

```xml
<RichText runs="{answer}"/>
<RichText runs="{screen}" wrap="false"/>
```

| Attribute | Default | Notes |
| --- | --- | --- |
| `runs` | none | Required. A `widget.Runs`; any other value is an error on the attribute. |
| `wrap` | `true` | Wraps each line at the width, as a `Text` wraps. `false` draws one row per line, cut at the right edge. |

A run's `Style` names a style of the view's themes, the name a `style` attribute takes, and lies over the element's own style. A name no theme declares fails the frame. `Raw` is a literal cell style, selected by `HasRaw` and laid over the named style. It is for colours that are the program's, such as the cells of a terminal emulator. The rule that a colour written in place fails the frame governs the document. A `Raw` the host hands over at run time is allowed.

A wrapped line breaks where a `Text` holding the same string breaks, and a run's style follows its characters onto the next row. The measured height is the rows drawn. An empty line is one blank row, and an empty `Runs` draws nothing and measures zero. A widget of your own reads a named style the same way, with `widget.Context.Style`.

Nothing in the library holds state of its own. Every one of them draws what its attributes say, which is why the host's model stays the only place anything is true. The element that moves is a `Spinner`. It moves because the engine counts its frame. `examples/gallery` is all of them on one screen.

## Animation

A `Spinner` changes without the host saying so. The engine keeps the frame counter, so no template passes one, and a widget that animates says so by implementing `widget.Animator`:

```go
// Animating reports whether the widget is still changing on its own.
Animating() bool
```

A program steps the animation by itself: its clock runs while something on screen moves, and stops when nothing does. A host with a loop of its own does the same by hand:

```go
view.Advance()                                    // move every animation on one frame
out, err := view.Render(props, width, height)     // draw the frame they arrived on
if view.Animating() { /* keep the ticker */ }     // false means nothing on screen is moving
```

`Animating` is about what is on screen, not about what exists. An element carrying `state="hidden"` or `state="collapsed"` is not drawn. It counts as nothing animating, and a view whose only animation is hidden reports false. Hiding the element is therefore what stops the repainting, with no switch anywhere. The states are docs/language.md §Visibility.

## Tooltips

```xml
<Button id="save" action="save" label="Save" tooltip="Writes the file to disk"/>
```

A widget with a `tooltip` shows the text when the pointer rests on it with no button held. The program waits `ProgramOptions.TooltipDelay`, and a pointer that moves starts the wait again. Any key, press, wheel turn or move takes the tooltip away. A negative delay shows none.

A tooltip is not a menu. It does not look like one. A `Menu` is a bordered box with a title. It takes the pointer. A tooltip is a filled strip with no border, in the theme's `tooltip` and `tooltipText` colours. It sits on the row under the pointer, or over the pointer at the bottom of the screen, and it never takes input.

A theme changes the look by declaring those colours.

The control on top decides. A popup over a button hides the button's tooltip, as it hides the button. `tooltip` on an element that is not a widget is an error: the pointer reaches widgets only.

A host with a loop of its own does what the program does:

```go
ui := view.UI()
if hid := ui.Observe(msg); hid { repaint() }   // Update calls Observe itself
dwell, waits := ui.Dwell()
if waits {
    time.AfterFunc(delay, func() { loop <- func() { if ui.ShowTooltip(dwell) { repaint() } } })
}
```

`ui.Tooltip()` reads the tooltip on screen.

## Writing your own

A widget takes every colour it draws with from the theme: `ctx.Color("color")` for an attribute that names one, `ctx.Theme.Named("accent")` for a name it knows. See docs/language.md §Colours.

A widget is a `widget.Native`: measure, then draw on what layout settled on.

```go
type clock struct{ at time.Time }

func (c *clock) Measure(maxW, maxH int) (int, int) { return 5, 1 }
func (c *clock) Draw(canvas cell.Canvas) {
    canvas.Text(0, 0, c.at.Format("15:04"), cell.Style{}.Bold(true))
}
```

The canvas clips, so a widget never checks its own edges. It also carries the style the element inherited, so a widget states only what it changes. The text above is bold in whatever colour the element has. `widget/widgettest` draws a widget with no view around it, for a test that asserts on the cells.

Bind it either per view or per element:

```go
// One instance, shared by every <Clock> in the view.
widget.NewRegistry().Bind("Clock", &clock{at: now})

// Or one per element, built from that element's attributes.
widget.NewRegistry().BindFactory("Clock", myFactory)
```

A factory declares the attributes it reads. Anything else on the element still reaches the stylesheet. The factory gets a `widget.Context`. That holds the evaluated attributes, the view's filesystem, the element's own directory, and whether the theme is dark. Attribute accessors take a fallback and report a failure rather than substitute one. A value nobody can parse is a mistake in the template.

A plausible substitute hides it.

Then opt into whatever else applies:

| Interface | What it adds |
| --- | --- |
| `Focusable` | Takes part in the focus ring. Returning false means disabled, and a disabled widget is unreachable by pointer too. |
| `Stateful` | Told focus, hover and press before each measure. A widget the pointer cannot reach is told the hover of the element around it. |
| `Composer` | Wraps the children written inside it: declare the `Insets` you keep on each side. `Draw` paints what sits behind the children, and the engine paints the children inside the insets. |
| `Overlay` | Draws over the children once they are painted. `Scrollbox` draws its scrollbar and its fade this way. |
| `Styler` | A style the children inherit. `Border` hands a button's face to its label this way. |
| `Scrolling` | Told where layout put its content, before it draws. |
| `Keyed` | Takes keys itself while it holds the focus, and answers with an edit. `Textbox` does. |
| `Arranger` | Says how those children are measured and placed -- fill, free (overflowing), or offset. |
| `Slotted` | Names the regions content can be written into, so a misspelt `<Button.Contnt>` fails when the view loads. |
| `Templated` | Names another element the engine wraps the children in, the way a WPF control template is a Border around a ContentPresenter. `Bind` hands that element back, so the widget's state can steer how it draws. `Button` is a templated `Border`. |
| `Stretcher` | Fills its parent on an axis but asks for none of it, so it never sizes a row or a column. `Rule` does. |
| `Anchored` | An opinion about where it sits on a `Canvas`. `Popup` says centre. |
| `Contained` | A `Canvas` keeps it whole on screen, and moves it back inside when it is placed across an edge. `Menu` asks for this. |

A widget that scrolls content of its own draws the library's scrollbar with `widget.Scrollbar`. `Draw` paints the track and the thumb in one column, `Thumb` says where the thumb is, and `At` turns a pointer row into a position. That `Draw` is for a drag. A `Scrollbox` draws its own bar from the same code.

The language is not a second-class one.
