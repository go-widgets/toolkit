# go-widgets/toolkit

[![CI](https://github.com/go-widgets/toolkit/actions/workflows/ci.yml/badge.svg)](https://github.com/go-widgets/toolkit/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/go-widgets/toolkit?display_name=tag&sort=semver&color=0d9488)](https://github.com/go-widgets/toolkit/releases)
[![pkg.go.dev](https://img.shields.io/badge/pkg.go.dev-toolkit-007d9c?logo=go&logoColor=white)](https://pkg.go.dev/github.com/go-widgets/toolkit)
![coverage](https://img.shields.io/badge/coverage-100%25-1a7f37)
![go](https://img.shields.io/badge/Go-1.26.4%2B-00ADD8?logo=go&logoColor=white)
[![license](https://img.shields.io/badge/license-BSD--3--Clause-blue)](./LICENSE)

Pure-Go widget toolkit that renders into an RGBA byte buffer. Zero
JS / DOM / canvas dependency — every widget composes pixels into a
caller-supplied `[]byte`, so the toolkit runs identically in
`GOOS=js GOARCH=wasm` (browser SharedArrayBuffer clients), on any
native target Go ships (native canvas backends, image files), or
in headless tests (screenshot-hash regressions).

## Goals

- **One toolkit per app**: consumers stop reinventing buttons,
  scrollbars, text fields. They import
  `github.com/go-widgets/toolkit` and compose.
- **Coherent theming**: a single `Theme` value cascades through every
  widget — change a colour at the top, see it everywhere.
  `LoadGTKTheme(css)` parses libadwaita / GTK3 `@define-color`
  declarations into a `Theme`, so any GTK-desktop palette (Adwaita,
  Juno, WhiteSur, Solarized …) drives the widget ink colours.
  `SlateLight(brand)` / `SlateDark(brand)` / `Slate(brand, dark)` is the Tailwind
  slate look with one brand accent (modelled on the go-authn account page, whose
  `#0079a8` it reproduces with the derived hover and ink): a slate-50 page, white
  cards, soft borders and shadows. `Frame.Card` is the card (rounded surface,
  shadow, heading over a hairline), `Chip.Style` the plain and brand pills, and
  `GraphView.CornerRadius` the rounded nodes and clusters. The host reads the
  system's light/dark preference and picks the variant.
- **Pure Go + CGO=0**: no C toolchain, no shared libraries. Builds
  for every Go target including `GOOS=js GOARCH=wasm`.
- **A11y bridge**: core widgets implement an opt-in `Accessible`
  interface (`A11y() A11yInfo`) so a host can `CollectA11y` and
  publish them to screen readers without rewriting every widget.
  `A11yInfo` carries role, name, value, range and the textbox states
  `Focused`, `Disabled`, `ReadOnly` and `Multiline` (WAI-ARIA 1.2
  aria-disabled / aria-readonly / aria-multiline; `Focused` is read from
  the widget's own focus state). `WalkA11y` returns each element with its
  bounds and a stable `Key` (a `/`-separated path of `@<id>` or
  `<Type>#<n>` segments) so a host can diff trees between frames: a
  widget that has a model identity implements `A11yID() string`
  (`A11yIdentified`), and keys survive scrolling, repaint and the
  insertion of siblings. `TextView`, `CodeEditor` and `Entry` take an
  `AccessibleName`.

## Non-goals

- **Not a CodeMirror replacement.** Complex web-grade editors are
  best embedded via an iframe overlay at the host level.
- **Not GTK.** No CSS engine, no SVG renderer, no full BiDi/IME. A
  broad primitive set — buttons, inputs, containers, feedback,
  overlays, structural rows, semantic banners, data displays,
  dashboard/data widgets, charts and desktop-shell pieces — around
  30 kLoC of widget code with roughly 40 kLoC of tests.

## Status

**Broad GTK 4 / DaisyUI / desktop-shell coverage.** The
widget set has grown well past the early parity passes into a full
application toolkit: widget types across inputs, containers,
overlays, structural rows, semantic banners, a dashboard/data suite,
a chart family, desktop-shell pieces (status area, wallpaper,
command palette), and a loading-screen **Skeleton** family. A
declarative `Container` + swappable `Layout` model (`FitLayout`,
`BoxLayout`, `BorderLayout`, `CardLayout`, `FlowLayout`) sits under
the convenience containers (`HBox`/`VBox`/`Grid`/`Frame`/`Dock`/
`Border`).

**HiDPI.** `SetMetricScale(2)` scales every pixel metric and the text
face. As of v0.355.0 that includes a `Frame`'s title bar, border and
padding (`Frame.Padding` is in logical pixels); at scale 1 nothing changes.

**Reduced pictures.** As of v0.443.0 a picture shown smaller than its source
is area-averaged on the reduced axis instead of sampled: `Image`, `Wallpaper`,
`MediaCard`, `PostCard`, `LinkCard`, `Browser` page images, `PagedView` and
every other widget that blits pixels. `Thumbnail` keeps its nearest-sample
default (`Area` selects the mean), except in a cell of more than 2^24 pixels,
which is handed to the painter. `painter.CellPainter` still takes one sample
per terminal cell.

**Native table, tree and tabs.** `NewNativeTable(columns, rows, selected)`,
`NewNativeTree(nodes, selectedPath)` and `NewNativeTabs(titles, selected)`
(v0.400.0) hand a window back-end a real `NSTableView` / `NSOutlineView` /
`NSTabView`, GTK4 `GtkColumnView` / `GtkListView` / `GtkNotebook`, or Win32
`SysListView32` / `SysTreeView32` / `SysTabControl32`; `Table`, `TreeView` and
`TabBar` stay as painted fallbacks. The table row and tab index travel through
`Number`/`OnNumber` (-1 = none), the tree path (`2.0.1`) through `Text`/`OnText`.
Bounds: `MaxNativeRows` and `MaxNativeTreeNodes` 100000, `MaxNativeColumns` and
`MaxNativeTabs` 64, `MaxNativeTreeDepth` 32. Sorting is not implemented. The
frame is keyed on `Native.Revision()`, so unchanged rows are never walked.

**159** exported widget types + 10 stock icons, **68 kLoC** of widget
code across 233 files, 100% statement coverage.

⛔ Those numbers are measured, not remembered, and the headline no
longer carries a version. It said **v0.109.0**, "~150 widget types"
and "~30 kLoC" while the repository stood at **v0.323.0** with 159
types and 68 kLoC — a README is read at whatever tag it ships in, so
a version written into its prose lies in every later one. The current
version is whatever `git tag` says; the rest re-measures in one
command each:

```sh
grep -hA3 '^type [A-Z][A-Za-z0-9]* struct {' $(ls *.go|grep -v _test)   | grep -cE '^[[:space:]]+Base$'          # exported widget types
cat $(ls *.go|grep -v _test) | wc -l       # lines of widget code
grep -lE '^[[:space:]]+MultiSelect bool' $(ls *.go|grep -v _test)
```

**Multi-row selection** is carried by exactly three widgets —
`ListBox`, `Table` and `TreeView` — and in all three it is reachable
from the **mouse and the keyboard**: Ctrl/⌘-click adds a row,
Shift-click takes a run, Shift + any movement key extends from a
fixed anchor (and shrinks back), Ctrl/⌘+A selects all, Ctrl/⌘+Space
toggles the cursor row without activating it. ⌘ is honoured as well
as Ctrl, because on macOS Ctrl-click is the secondary click and
cannot also mean "add this row".
Pure Go, no CGO, stdlib only. Builds for `GOOS=js GOARCH=wasm` and
every native target Go ships.

| Family       | Widgets                                                            |
| ------------ | ------------------------------------------------------------------ |
| Base         | `Widget`, `Base`, `Rect`, `Event` (+ IME composition), `Theme`, `RGBA`, `Accessible`/`A11yInfo`, `Focusable`, `Measurer` |
| Text         | bitmap 5x7 + anti-aliased `NewTrueTypeFont`, one-call AA default `UseOpenTypeText`, global `SetFont` + per-widget `Base.Font`, `DrawText`, `TextWidth`, `Label` (`Wrap` breaks the text over lines inside its width, inside a word wider than the line too, and `HeightFor(width)` tells a layout the height it needs; a `Button` caption wider than its face wraps the same way, `Button.HeightFor`; `WrapLines` is the shared breaker), `Logo` (an SVG logo widget, a neutral mark when there is none, `DrawLogo`) and `LogoRows` (a list row: logo, title, subtitle, wrapped inside the row) |
| Action       | `Button`, `ToggleButton`, `CheckButton`, `RadioButton` + `RadioGroup`, `Switch`, `SplitButton`, `IconButton`, `CycleButton`, `Chip`, `SegmentedBar` |
| History      | `UndoStack` (an application's command history: `Do`/`Push` steps that undo and redo themselves, labels, a limit, re-entrancy guarded; `Bind` keeps an Undo and a Redo `Action` enabled exactly when there is something to undo or redo); a `TextView`'s own history as a value (`History`/`SetHistory`, so one view showing several documents keeps each one's undo apart), `CanUndo`/`CanRedo`, `OnHistory`, `ReplaceText` (an undoable whole-buffer replace); a zero `TextView{}` is an empty text, and a caret the host set outside the text is brought back into it by the next key, character or completion |
| Input        | `Entry`, `TextView` (and so `CodeEditor`) + `Selection` + IME preview + `Composer` (`SetPreedit` with cursor and underline segments, bounded to 256 runes, `CommitText`, `CancelPreedit`, `CompositionRect` for the candidate window; `FocusedComposition(root)` finds the focused field, and the Cocoa, GTK and Win32 hosts of `go-widgets/window` drive it) + `textinput.Client` (`github.com/go-widgets/textinput`: UTF-16 offsets, marked-text composition, `ReplaceInput`, `InputRect`) + optional `Highlighter` (syntax spans) + `ShowLineNumbers` gutter + size-to-content (`NoVerticalScroll` lays out every line, keeps the horizontal bar; `PreferredHeight()` is an `Observable[int]` following lines, font and width), `SpinButton`, `Scale`, `RangeSlider`, `SearchEntry`, `TagField`, `ComboBox`, `FormField`, `Validate`/`Rule` |
| Terminal     | `Terminal` (an xterm-subset emulator over the pure-Go `vt.Screen` model: cursor movement, erase, insert/delete, scroll regions, SGR 16/256/truecolor, bounded scrollback, selection + copy/paste, key encoding, `ClaimsKey` for hosts with global shortcuts, `SetFont` + `SetCellSize` (pin a cell box such as 16x16 and an OpenType face; the grid is refitted and `OnResize` fires, like `TerminalView.SetCellSize`; with no pinned box the cell is sized as `TerminalView` sizes it, from the widest advance of the space and printable ASCII, with the bitmap cell for a font reporting no metrics), `SetPadding` (a gap between the frame and the cell grid, `DefaultTerminalPadding` = 8 logical px on every side, scaled with `MetricScale`; the grid is fitted inside it, so a host that sized the widget as cols×cell width gets fewer columns and rows (3 each with the default 6x7 bitmap font at scale 1, 1 each from 16 px cells) — `SetPadding(0)` restores the flush layout); safe for untrusted output — no reply channel, every OSC/DCS/APC string discarded, so no clipboard write, no links, no title, no reports; parser fuzzed), `TerminalView` (Cols×Rows `TermCell` grid, block cursor, wrap/scroll, per-cell FG/BG; wants a monospace font: the cell width is the widest advance of the font's space and printable ASCII, so a proportional TrueType face fits every ASCII advance (ink reaching past the advance, such as an italic lean, is drawn into the neighbouring cells up to a line height — the em size for a face with no line metrics — and cut beyond; the damage of a cell takes in the same margin), and a font reporting no metrics falls back to the default bitmap cell; `SetCellSize` pins it, and `SetFont` after layout re-tiles the grid at once and reports the view as damaged; a font changed some other way — the `Font` field assigned, or the global font replaced — is taken up by `Terminal` and `TerminalView` at the next frame of a `Scene` (their `CheckFields`), or at their next `Draw` in a host that draws them itself: they re-tile, report the whole widget and, for `Terminal`, fire `OnResize`) |
| Selection    | `ListBox`, `TreeView`, `DropDown`                                  |
| Wrapped text | `WrapList` (read-only, scrollable items wrapped to the widget's own width, re-wrapped on resize, one line pitch above the glyph box so lines never overlap, never a line wider than the widget; a `WidthMeasurer`, so a column sizes it with `AddNatural`) |
| Containers   | `Container` + swappable `Layout` (`FitLayout`, `BoxLayout`, `BorderLayout`, `CardLayout`, `FlowLayout`); convenience wrappers `HBox`, `VBox` (flex, fixed or measured children, and `AddOptional`: a fixed child left out, with the ones after it, when the flexible children would keep less than a given room), `Grid`, `Frame`, `Dock`, `Border`, `Stack`, `Overlay`, `Paned`, `Splitter` (N panes with draggable, focusable dividers after the WAI-ARIA window-splitter pattern: fixed panes sized by an `mvvm.Observable`, flexible ones by weight, min/max, collapse on double-click, Enter or a drag to the minimum, a `Default` size or weight a double-click restores on a divider with nothing to collapse, arrows/Home/End/Enter, 3:1 divider and focus ring, resize cursor; panes close and reopen through `Open(i)`, an `mvvm.Observable`, the last `Essential` pane refusing, with `ClosablePane` for a titled header and a close button), `Expander`, `Accordion`, `ListPane` (a framed list over a bar of joined square icon buttons, Add / Remove / `Extra`, in the `ListBarMac`, `ListBarWindows` or `ListBarGNOME` style, `ListBarStyleFor(goos)` choosing the platform's; the bar is a toolbar for assistive technology, Delete fires Remove, Backspace too on Mac); declarative `Node` builder + `ViewController` (`LookupAs`) |
| Tabs         | `Notebook`, `ViewSwitcher`, `Carousel`                             |
| Scroll       | `ScrollView`, `Scrollbar`                                          |
| Feedback     | `ProgressBar`, `ProgressCircle`, `LevelBar`, `Spinner`, `Image`, `Tooltip`, `Notification`, `Toast`, `Banner`, `Alert`, `Badge`, `LoadMask`, `Backdrop`, `FocusRing` |
| Loading      | `Skeleton` (Text/Rect/Circle/Avatar/Block kinds, shimmer via `SetPhase`), `SkeletonGroup`, `NewSkeletonCard`, `NewPageSkeleton` |
| Structure    | `Card`, `HeaderBar`, `ActionRow`, `Breadcrumbs`, `Steps`, `Avatar`, `Rating`, `Stat`, `Kbd`, `ChatBubble`, `Diff`, `Pagination`, `DropZone` |
| Ink          | `InkPad` (a freehand signature pad: strokes are an `mvvm.ObservableList` of normalised points, `Empty()` an observable, `Undo()` and `Clear()`; `MaxStrokes`/`MaxPoints` (64 / 8192 by default) refuse further ink and fire `OnFull` once; points under a pixel apart are dropped; it takes the drag and release itself through `PointerGrabber`, so a `ScrollView` around it hands it the gesture instead of panning; drawn through `painter.PathPainter`, the frame only on a painter without one; `Image()` / `PNG()` export the ink cropped, on a transparent ground, at most 900×600, and an empty pad refuses with `ErrInkEmpty`; the stroke path is fuzzed) |
| Navigation   | `Menu` + `MenuItem.Shortcut`, `MenuBar` + `Alt+letter`, `ContextMenu`, `Popover`, `CommandPalette`, `Dialog`, `MessageDialog`, `Wizard` |
| Window       | `Window`, `WindowDecoration`, `DecoButton` (client-side decorations) |
| Bars         | `Toolbar`, `AppDock` (a launcher bar with hover magnification; a `Widget` like the rest: `HitTest` answers a bool, `ItemAt(x, y)` the item index or -1, items are button nodes of the accessibility tree, and `Disabled` stops clicks and the swell), `PagingToolbar`, `Statusbar`, `Ribbon` (Office-style tabs of groups of large/small buttons, toggles, split buttons, drop-downs, a gallery and a size grid (`RibbonGrid`, the Table picker: the pointer or the arrow keys light the cells from the corner, a caption says "3 × 2", `OnGrid(cols, rows)` runs); scales down by group priority, collapses, keytips, tooltips with shortcuts; every control is an `Action`, state is `mvvm.Observable`), 10 stock `DrawIcon*` helpers |
| Composite    | `FileChooser`, `FileTree` (an Explorer over paths: rename in place, new file/folder, delete with confirmation, drag to move, drop from outside, context menu, APG treeview keys, type-ahead, and a per-entry `FileStatus` for a versioned working tree — modified, added, deleted, untracked, conflicted — marked `M`/`A`/`D`/`?`/`!` and spoken in `A11y`; `SetRepository(vcs.Repository)` fills the marks from a `go-widgets/vcs` repository (the git driver is the separate module `go-widgets/vcs/git`), marks a folder `M` when anything under it has a mark and `!` when anything under it is conflicted, and refreshes whenever `Entries` changes (off the UI goroutine when the host sets `PostUI`, newest refresh wins; in `js/wasm` `RefreshStatus` always refuses with `ErrSyncStatusBlocks`, and so does any refresh without `PostUI`: the tree never calls `Status` on the UI goroutine, only from a background one; a `Status` that waits for a worker's reply would deadlock the single thread there, and the tree cannot tell it from one that only reads a snapshot, so it refuses both, and a `Status` used in the browser must be safe to call from another goroutine (a round trip, or a mutex-guarded or immutable snapshot) — set `PostUI` and use `RefreshStatusAsync`), so a repository view needs no hand-rolled tree; `Annotate func(path string, dir bool) string` adds the **host's own** short mark per row — "3 copies", "not backed up", "38 % smaller as WebP" — for the facts no closed vocabulary can cover, the opposite choice from `FileStatus` and for the opposite reason: it is drawn inboard of the status mark so neither column shifts when the other appears, spoken in `A11y` because a glyph in a colour reaches only some readers, handed the **path** rather than the label since two folders can both hold `cover.jpg`, and coloured by the widget rather than the host because a mark nobody can read is a decoration), `ForgePane` (the pane of an editor that works against a code forge: forge, repository, branch and folder, Connect or sign in or a frame slot, Load, Propose changes…, Check for changes, Take theirs, Open the pull request, and a wrapped note. It is the view only: everything it shows and does is behind the `ForgeModel` interface of `mvvm` observables and commands, so the toolkit links no forge code. Three layouts by `ForgeMode`: client, frame — `FrameRect` is where the host lays a credential frame — and server; its words are the `forge.*` keys of `MessageKeys`. A model that also implements the optional `ForgeCommitter` (commit message, author name and email, `Commit`, `Push`) adds those controls in every layout, for a git-transport model with no forge REST API; `Repo` is shown as given, so it may be a full remote URL. The forge drop-down and the Folder field are optional too (`ForgeChooser`, `ForgeLocatable`, found by type assertion). A capability the model lacks is a control that is not there (a nil command, or an optional interface not implemented: no hit target, no focus, no announcement, absent from `Parts`, the row closed up); a state that is not yet right greys it; the token field is masked and never copied, cut or exposed to accessibility in clear), `ColorChooser`, `ColorPicker`, `FontChooser`, `FontPicker` (a font by name: a family drop-down, optionally a weight and a pixel size, reporting a `FontSpec`; a family the list lacks is added, never replaced), `ContrastBadge` (the WCAG 2.x ratio of an ink on a ground, as "4.52:1 AA" / "Fail", with `ContrastGrade` for the AA/AAA thresholds of normal and large text), `Calendar`, `DatePicker`, `DateRangePicker`, `TimePicker`, `MarkdownView`, `MarkdownEditor` |
| Data suite   | `Table` (cell edit, frozen columns, group rows, aggregates, row-expanders, `Framed` outer edge and `RowLines` in `theme.Border`), `TreeTable`, `PropertyGrid`, `Inspector` (labelled rows under section headings, each with the editor of its kind: a colour through `ColorPicker`, a font through `FontPicker`, a number with a unit, an enum, text; every value a style-sheet string, and a value an editor cannot show is kept and drawn as text, never rewritten), `Kanban` (drag cards), `Gantt` (drag/resize bars), `Agenda`/`AgendaCalendar` event calendar (week/month/quarter/year, colour-coded calendars, sidebar, inline editor) |
| Text compare | `DiffView` (two texts compared side by side or inline: the changed words of a changed line marked (`WordChanges`), long lines wrapped with both sides level so nothing is cut, line numbers of both, unchanged runs folded around `Context` lines, an overview ruler of the changes, ↑/↓/PageUp/PageDown/Home/End, F7/Shift+F7 or n/p to the next/previous change (outlined); colours from the theme's darkness, text at 4.5:1 and markers at 3:1 in both default themes, +/- marks so it reads without colour); `textdiff` (a pure package, no widget): the shortest line edit script (Myers O(ND), linear space, a work budget past which a block is replaced whole), `Hunks` with context, `Unified` (diff -u), `SideBySide` rows; fuzzed |
| Document     | `PagedView` (a page viewer over pre-rendered bitmaps — or over sizes alone, with a host drawing the pages through `PageRect`: `SetPageSizes` lays out, cards and all, what it will not blit; `SetPageBitmap` fills one page in afterwards, so a viewer of a five-hundred-page document lays out all of them while holding bitmaps for a window around the reader, and a coarse stand-in can be replaced by a sharp rendering without the page changing shape): a continuous stack of page cards or one centred page with prev/next, its own toolbar, uniform zoom, keyboard and wheel navigation (a wheel notch past a page's edge flips, so a tall page scrolls within itself first), and two **sticky** fits — `PagedFitWidth` and `PagedFitPage` — re-derived on every resize, page change and new document, because a page fitted once and then resized is a page that no longer fits; a manual zoom turns the fit off. `PageAt` and `ScrollToPage` are an exact inverse pair, which is what turns a click on a page into a source position and a caret move back into a scroll. `TextSelection` is the selection over a host's text runs (press, drag, `SelectedText`, `CopySelection`): `SelectedRects` answers *where* the selection is, as the rectangles `Draw` paints — by construction, since `Draw` is a loop over it, so a host that writes a PDF highlight annotation over the selected words marks exactly what the reader sees lit, instead of re-deriving the covered spans and drifting |
| Charts       | `LineChart`, `BarChart`, `PieChart`, `AreaChart`, `ScatterChart`, `RadarChart`, `Gauge`, `Sparkline` |
| Node editor  | `NodeGraph` over a `NodeGraphModel` (nodes with typed input and output ports, edges, `Selected` and `View` as `mvvm` observables, a `Subscribe` change stream): drag a node to move it, drag from an output port to an input port to connect (compatible inputs ringed, `Compatible` decides the types, `OnReject` hears a refused drop), drag the background to pan, Ctrl or Cmd plus wheel to zoom 25 to 400 % around the pointer, Delete removes the selection, arrow keys move between nodes, `+`/`-`/`0` zoom; the model refuses self-loops, duplicates, unknown ids and anything over 2000 nodes, 8000 edges, 32 ports per side or 1e6 coordinates (`NaN` becomes 0); nodes and edges are exposed to assistive tech as tree and list items |
| Graphs       | `GraphView` over a `GraphViewModel` (clusters, nodes, edges, selection and filter as `mvvm` lists and observables): nodes in cluster boxes, each sized by its own members and flowed in rows on a stable layout that never moves on an edge update, a scrollbar, wheel and arrow-key reveal when the clusters overflow the view, edge width by weight, denied edges dashed in the error colour, category colours (Okabe-Ito by default), legend, click and arrow-key selection, filter dimming; zoom 25 to 400 % in steps of 25 (`Zoom()`, the `PagedView.Zoom()` contract) with Ctrl or Cmd plus wheel, two-finger pinch or `+`/`-`, pan by dragging the background or with Shift plus wheel (`Pan()`), `0` or `FitToView()` to fit; labels follow the zoom (a font that implements `FontScaler`: the bitmap and TrueType fonts; `ScaleFont`), edge labels hide under 50 % |
| Shell        | `StatusIcon`, `StatusArea`, `Wallpaper`, `Thumbnail`               |
| Motion       | `Easing`/`Tween` (`Linear`, `EaseIn*/Out*/InOut*`), `GestureRecognizer` |
| Theming      | `LoadGTKTheme(css)` (GTK3 + libadwaita @define-color → Theme)      |

### Several people in one buffer: where a keystroke lands

`collabui.CollabText` binds a `CodeEditor` to one text part of a
[`go-crdt/collab`](https://github.com/go-crdt/collab) session. The merge is the
CRDT's and the binding adds none of it — but **where** an edit is applied is the
binding's, and the two are not the same question.

A peer's edit merges into this replica the moment it arrives off the wire. The
editor is repainted later, when the host runs the closure the binding handed it.
In between, the screen shows one text and the replica holds another, and a
keystroke in that window was aimed at the screen. Replayed at its raw offset it
lands somewhere else — and both replicas agree on the result, which is why it
does not look like a bug. It was one:

| the person did | and got, before | now |
|---|---|---|
| typed `Y` at the end of the `abc` on screen, while `Xabc` had merged | `XabYc` | `XabcY` |
| deleted the `bc` on screen, while a peer's `X` had landed between them | `acd` — **the peer's `X` destroyed** | `aXd` |

So a local edit is carried across that gap before it is applied — the inclusion
transformation of Ellis & Gibbs (SIGMOD '89), on the one side Jupiter
(Nichols et al., UIST '95) transforms on: our own operation against what has
already merged. Two rules, both in `rebase.go`:

- An offset moves with what landed before it, stays put at it, and goes the
  same distance into what replaced it — never to the start of the span.
- **A deletion takes the characters the person could see and not the ones they
  could not.** A peer's insertion inside the deleted range is not part of what
  was selected, so the range is deleted around it. Placement is a guess; a
  character that was on somebody's screen a moment ago is not.

Shown in `collabui` by two real sessions over a loopback WebSocket, driven into
the losing interleaving on purpose rather than raced for, and fuzzed.

### Binary size: a program links what it uses

The toolkit is one large package, and that is fine for the linker: Go's
dead-code elimination keeps only what is reachable from `main.main` **and
from the init tasks of every imported package**
(`cmd/link/internal/ld/deadcode.go`). Widgets a program never touches are
dropped. What is not dropped is anything a package-level initializer or an
imported package's `init` reaches — so the toolkit keeps its own initializers
empty of work and avoids importing packages whose `init` drags code in:

- `Material` and `Thumbnail` use the codec-free `github.com/go-images/images/ops`,
  not `github.com/go-images/images`, whose decoders register themselves in `init`
  (about 1.7 MB of WebAssembly code).
- `CollabText` moved to **`github.com/go-widgets/toolkit/collabui`**: it needs a
  live `go-crdt/collab` session, whose transports pull `net/http` and `crypto/tls`.
  `CollabSheet` and `IsoCRDTDocument` need only `go-crdt/crdt` and stay here.
- The e-mail `Rule`'s regexp, the built-in iso icon registry and the
  `RichEditorToolbar` button table are built on first use, not by initializers.
- The toolkit does not import `github.com/go-icons/iconoir`, whose single
  `//go:embed` of about 1,500 SVGs the linker cannot trim (#588). The 40 glyphs
  its widgets draw are copied into `iconset_gen.go` (Iconoir's MIT notice kept),
  and a test fails when that copy is stale. A program that needs arbitrary
  Iconoir names imports **`github.com/go-widgets/toolkit/iconoir`** and pays for
  the whole set on purpose; one that draws a known handful hands their SVGs to
  `SVGIcon`. A wasm program holding a `RichEditorToolbar` went from 1.52 MB to
  1.32 MB gzipped (5.87 → 4.75 MB raw). An icon-only bar button draws its
  glyph at a fraction of the button with `SVGGlyph(svg, num, den)`; a small
  Tabler set is in `github.com/go-widgets/tabler-icons`. An icon is drawn
  **fitted and centred in the box it is handed, aspect kept** (SVG 2 §8.7,
  `meet`): a square glyph in a 40x18 slot is 18x18, never stretched (a root
  `preserveAspectRatio="none"` stretches it over the box instead, rasterised at least box-sized per axis and
  only ever shrunk). The root is found by local name (`<svg:svg>` too) within
  its first 64 KiB; viewBox entities are decoded, NaN/Inf mean no viewBox, and
  `defer none` is not accepted (SVG 2 has no `defer`). The box is
  in device pixels like every rect; a HiDPI host hands its logical size times
  the pixel ratio (`18 * ratio`), so the glyph is the same logical size at any
  ratio. The glyph is as large as the box allows: to draw an 18-px icon in a
  32-px row, pass an 18-px box, not the row. Only an SVG whose root `<svg>` has
  a `viewBox` is sized to the box; one without renders at the rasteriser's
  default scale (2) and is centred, scaled down only if it is larger.

Measured with `go build -ldflags=-dumpdep` on a `GOOS=js GOARCH=wasm` program
that draws one `Label` (`-ldflags="-s -w"`, gzip -9):

| | raw | gzip |
|---|---|---|
| v0.343.1 | 10.49 MB | 2.88 MB |
| v0.345.0 (this list) |  7.48 MB | 2.13 MB |
| v0.345.1 (go-opentype WOFF2 inflates without `net/http`) |  5.66 MB | 1.61 MB |

What remains is mostly the runtime and the OpenType stack the text renderer
needs. To see what keeps a symbol in your own program, build with
`-ldflags=-dumpdep` and follow the first-parent chain from the symbol back to
`main.main` or `go:main.inittasks`.

### v0.379 breaking change: Iconoir drawing moved to `toolkit/iconoir`

`toolkit.DrawIconoir(p, r, name, ink)` is now `iconoir.Draw(p, r, name, ink)`
and `toolkit.IconoirNames()` is `iconoir.Names()`, in
`github.com/go-widgets/toolkit/iconoir`; `iconoir.Drawer(name)` returns the
drawer for an `Icon` slot. See *Binary size* above for why.

### v0.357 breaking change: `Focused()` is now `HasFocus()` on the editors

`TextView`, `CodeEditor` (through its embedded `TextView`), `RichEditor` and
`AddressBar` used to return their focus `*mvvm.Observable[bool]` from
`Focused()`, which collided with `Focusable.Focused() bool`. The accessor is
now `HasFocus()` (`ed.Focused().Get()` becomes `ed.HasFocus().Get()`), and all
four implement `Focusable` — `Focused()` reads and `SetFocused(bool)` writes
that same observable — so Tab traversal in a container now reaches them.

### v0.6 breaking change

`Widget.Draw` signature moved from

```go
Draw(surface []byte, surfaceW int, theme *Theme)
```

to

```go
Draw(p painter.Painter, theme *Theme)
```

where [`painter.Painter`](https://github.com/go-widgets/painter) is
a 5-primitive interface (`FillRect`, `StrokeRect`, `PutPixel`,
`Text`, `Size`). Existing callers that had a `[]byte` + width
migrate one line:

```go
// before v0.6:
wg.Draw(surface, w, theme)

// v0.6+:
p := painter.NewPixelPainter(surface, w, h)
wg.Draw(p, theme)
```

The `[]byte` is still writable + owned by the caller — the
`PixelPainter` just wraps it so the primitives translate to writes.
All other widget APIs (`Bounds`, `SetBounds`, `HitTest`, `OnEvent`,
`NewButton`, …) are unchanged.

`toolkit.Rect` + `toolkit.RGBA` became type aliases of
`painter.Rect` + `painter.RGBA`, so cross-package assignments work
transparently.

The 10 `DrawIcon*` helpers also lost their `(surface, surfaceW)`
prefix; new signature is `DrawIconX(p painter.Painter, r Rect, ink RGBA)`.

### Earlier releases

- **v0.9** — 8 widgets: SplitButton (button + attached dropdown arrow),
  IconButton (toolbar-icon variant), Stat (KPI card with trend
  indicator), Timeline (vertical event log), DropZone (dashed file
  drop target), Chip (removable tag), FormField (Label + Child +
  Help/Error), ProgressCircle (approximated circular progress).
- **Skeleton (loading placeholders)** — shape kinds Text (rounded
  bars, tunable LineH/LineGap/LastFrac/Radius), Rect (rounded media
  block), Circle (avatar), plus the original Avatar/Block swap-parity
  kinds. Optional diagonal shimmer band (a lighter tint over
  Theme.SurfaceAlt, working in light + dark) driven by `SetPhase(t)`
  advanced per frame. `SkeletonGroup` composes primitives; presets
  `NewSkeletonCard(bounds)` (avatar + 2-line header + media block) and
  `NewPageSkeleton(bounds)` (top bar + paragraph groups + image blocks,
  the webengine browser client's loading screen).
- **v0.8** — 12 widgets: Avatar, Skeleton (Text/Avatar/Block kinds),
  Rating, Toast (transient bottom-of-screen), Banner (persistent
  full-width), Popover (Visible container for a Child), ActionRow
  (libadwaita Title/Subtitle/Prefix/Suffix), ViewSwitcher (segmented
  tab picker), ChatBubble (User/Other bubble), SearchEntry (Entry
  with prefix + clear), Diff (Context/Added/Removed colored lines),
  Pagination (prev/numbers/next with disabled ink).
- **v0.7** — 9 widgets: Switch (iOS-style toggle distinct from
  ToggleButton), Badge (auto-sizing pill), Kbd (keyboard-shortcut
  chip), Alert (Info/Success/Warning/Error semantic banner), Card
  (Title/Body/Footer three-zone), Breadcrumbs (chevron path),
  Steps (numbered indicator with connector), HeaderBar (Start/Title/
  Subtitle/End GTK CSD), Table (Columns/Rows/Selected data grid).
- **v0.6** — Painter back-end abstraction. Every widget's `Draw`
  now takes a [`painter.Painter`](https://github.com/go-widgets/painter)
  instead of a fixed `[]byte` + stride pair, so the same widget code
  renders into a pixel buffer (WUI browser canvas, GUI native window,
  image file), a terminal cell grid (TUI), or an SVG stream.
- **v0.5** — Toolbar / Statusbar / FileChooser / ColorChooser /
  Calendar, Selection on TextView, `LoadGTKTheme(css)`, 10 stock
  icon helpers.
- **v0.4** — 34 widgets. Toolbar / Statusbar, FileChooser /
  ColorChooser / Calendar, Selection model on TextView,
  `LoadGTKTheme(css)`.
- **v0.3** — 28 widgets. TextView (multi-line editor), Menu/MenuBar,
  Dialog/MessageDialog, Tooltip, DropDown, TreeView.
- **v0.2** — 22 widgets. Layout containers (HBox/VBox/Grid/Frame),
  scroll (ScrollView/ListBox), input (Entry/Check/Radio/Toggle),
  structural (Stack/Notebook/Paned/Expander), feedback
  (ProgressBar/LevelBar/Scale/SpinButton/Image/Spinner), bitmap font.
- **v0.1** — scaffolding. Widget interface, Theme value, Button +
  Label, primitive event dispatch.

### Next (v1.0 sketch)

Widget coverage is now materially complete versus GTK 4 + DaisyUI 4.
The remaining pre-1.0 work is around the *edges* of the widget
model, not the widget catalogue:

- ~~**Font family plumbing**~~ — **done (v0.20)**: a `Font` interface
  (`Advance`, `Height`, `Draw`) + a scalable built-in bitmap font.
  `SetFont(NewBitmapFont(2))` doubles all text ("retina"), and every
  widget re-lays-out because metrics are now read at draw time.
  **Breaking:** `GlyphHeight` / `GlyphAdvance` and the metric-derived
  dimensions (`CardHeaderH`, `DatePickerFieldH`, `DiffLineH`,
  `FormFieldLabelH`, `TimelineEventH`, `CardFooterH`) are now
  **functions** — append `()` at call sites when upgrading.
  Extended since with anti-aliased vector text
  (`NewTrueTypeFont(ttf, px)`) and, from **v0.34**, a **per-widget
  font**: set `widget.Font` (the exported `Base.Font` field) to give one
  widget its own face/size — e.g. a 10px badge next to a 22px title —
  while every other widget keeps the global `SetFont` font. A widget
  with no `Font` set (the default, `nil`) renders exactly as before.
  Since **v0.77**, `UseOpenTypeText()` turns on anti-aliased, shaped
  text for the whole UI in **one call** — it installs the bundled
  Atkinson Hyperlegible face (from `github.com/go-opentype/fonts`, no
  extra imports, `js/wasm`-safe) as the active font, so consumers get
  crisp AA/multi-script glyphs without sourcing a face of their own.
  Use `UseOpenTypeTextSize(px)` for a specific size, or
  `DefaultOpenTypeFont(px)` to compose the default face into a
  `NewFallbackFont` chain (add a CJK/Arabic face) before `SetFont`. The
  5x7 bitmap stays the compiled-in default (so existing pixel/metric
  tests keep their geometry); AA is an explicit opt-in, and `SetFont(nil)`
  restores the bitmap.
- ~~**First-class drag-and-drop event kinds**~~ — **done (v0.16)**:
  `EventDragStart` / `EventDragMove` / `EventDragLeave` / `EventDrop`,
  plus a `DragSource` / `DropTarget` interface pair and
  `SplitDropPayload` / `JoinDropPayload` for multi-item payloads.
  DropZone dropped its synthetic-`EventChar` seam and now drives its
  hover cue + `OnDrop` from the formal lifecycle as a `DropTarget`.
- ~~**Context menu helper**~~ — **done (v0.17)**: `ContextMenu`
  wraps a `Menu` as a right-click popup — `Popup(x, y)` shows it at
  the cursor, it auto-sizes to its items, clamps itself inside the
  surface, and dismisses on outside-click.
- ~~**Overlay layout container**~~ — **done (v0.18)**: `Overlay`
  stacks z-ordered `Layers` above a primary `Content` child, so
  Popover / Toast / Notification / Tooltip / ContextMenu float
  without hosts arranging z-order. Events route top-down; `Modal`
  makes a miss swallow (backdrop) instead of falling through.
- ~~**A11y bridge**~~ — **done (v0.19)**: an opt-in `Accessible`
  interface (`A11y() A11yInfo` — role + name + value) implemented by
  the core widgets (Button/Label/Entry/CheckButton/RadioButton/
  Switch/Scale), plus `CollectA11y([]Widget)` so a host republishes
  them to the platform layer (WAI-ARIA on wasm, TTY metadata on tui).
- ~~**Application i18n and theme mode**~~ — **done**: `Catalog` (per-locale
  message tables, plugs into `SetLocalizer`), `NegotiateLocale` (browser
  languages → best match → fallback), `i18ntest.Check` (fails on a key missing
  from a locale or a translation whose fmt verbs differ), a theme registry
  (`RegisterThemeFamily`) and `ThemeManager` with `ThemeMode`
  Dark / Light / System; System follows a host-provided `ColorScheme`
  (prefers-color-scheme in a browser) live and tells its subscribers.

## Changes in v0.418.0

- **Shed children are not drawn.** `HBox` and `VBox` give a child they have no
  room for (`AddOptional`, or a fixed child squeezed out) empty bounds and no
  longer call its `Draw`. Before, a `Label` given empty bounds still centred its
  text on them and left glyphs at negative offsets, in the window's top-left
  corner.
- **`TimeSeriesChart.Location`** (`*time.Location`) picks the zone of the time
  axis labels and of the vertical grid ticks; nil means `time.Local`, as
  before.
- **Breaking: `toolkit.GraphNode` is no longer comparable** (it holds the
  slices `Badges` and `Toggles` since v0.415.0, so `==` and use as a map key no
  longer compile). Compare node lists with `reflect.DeepEqual` or an explicit
  equal function, or compare the ids.

## Self-reported damage (since v0.424.0)

A widget can now tell the scene what it changed, instead of the application
calling `Scene.Invalidate`:

- **`toolkit.Damager`**: embed it in a widget and call `MarkDirty()` (whole
  widget) or `MarkDirtyRect(r)` (`r` in the widget's own `Bounds()`
  coordinates) after changing its appearance. The next `Scene.Render` repaints
  exactly that, several reports in a frame coalescing. Unhosted, both are one
  nil check and allocate nothing.
- **`toolkit.DamageSink` / `toolkit.DamageReporter`**: the interfaces a host
  implements and a widget exposes (`SetDamageSink`, `DamageSink`). The scene
  attaches its node as the sink when a widget enters it and detaches only that
  sink when the widget leaves, so a widget moved to another scene keeps the new
  scene's sink.
- **Automatic damage in `Scene`**: a widget added to the tree is painted, a
  removed one leaves its vacated rectangle repainted (and its index entry is
  freed), a widget moved by a layout pass or between containers is repainted at
  its old and new place, and a scrolled `ScrollView` is repainted. A report from
  a widget inside a scrolled `ScrollView` lands where it is painted.
  `Scene.Invalidate` for a widget in a scrolled view now damages the painted
  position as well.
- **`Entry`** reports its own damage: typing, caret keys, focus, `SetText`, a
  bound `Text()` and an IME preedit repaint the field with no `Invalidate`.
- **`TextView`** edits report the rows they changed. With your own implementation
  of the `Font` interface, an edit reports the whole view instead: the interface
  does not say how far a glyph may paint outside its row. The toolkit's bitmap,
  TrueType and fallback fonts keep row damage.
- **Host row renderers are clipped.** What `ListBox.ItemRenderer` or
  `TreeView.RowRenderer` paints is cut at what a change of its row repaints: the
  row, plus the room that font's glyphs may take outside a line — "font" meaning
  the list's or tree's own one. `FileTree`, `ColumnBrowser` and the completion
  popup follow the font they draw their rows with. The `Render` of a
  `virtual.VirtualList` or `virtual.VirtualGrid` is cut at the rectangle it is
  given. A renderer that drew into neighbouring rows no longer can; a painter
  without clipping does not enforce it.
- **`toolkit.PaintBounder`**: a widget that paints outside its `Bounds()`, such
  as a popup, implements `PaintBounds() Rect` (same coordinates) to say how far.
  The scene clips that widget's reports to it instead of `Bounds()`, and repaints
  where it painted last frame once it shrinks. Containers that translate or clip
  their children still do, it does not make the widget opaque there, and it does
  not change where clicks go.
- **`FileTree`** reports its rows, selection, focus ring, footer, drop outline
  and context menu, including the part of the menu and its submenus outside the
  tree's bounds. A composite that keeps a `FileTree` private and forwards its
  reports must implement `PaintBounds` itself, or that part is still clipped to
  the composite's bounds. **Pointer events reach submenus at any depth** (since
  v0.461.0) when the host forwards them: `ContextMenu` and `Menu` route a click
  or a move to whichever open menu is under it, and a click on none of them,
  level with a row or not, fires nothing. `FileTree.HitTest` still answers for
  the tree's bounds only, so a container that routes by it does not deliver
  clicks outside them. **`scene.RegionSet.Area`** saturates at `math.MaxInt`.
  **`ColumnBrowser`** reports the columns and preview a
  pick or `SetRoot` adds or drops.
- **`scene/scenetest.SelfReportOracle`**: a test helper that replays a script of
  model changes without ever calling `Invalidate` and fails when the
  incrementally repainted framebuffer differs from a full `Draw`.
- **Assigning a public field** of `Entry`, `ListBox`, `virtual.VirtualList` or
  `virtual.VirtualGrid` (`entry.Placeholder = "x"`, `list.Items = items`, `RowHeight`, `MultiSelect`,
  `Model`, `ScrollOffset`, the focus ring...) is noticed too: the optional
  `toolkit.FieldChecker` interface lets the scene call `CheckFields()` once per
  frame, before painting, and the widget reports itself when a field differs from
  the copy it kept at the previous call (the very first call a widget ever gets
  only records the copy; it is not repeated when the widget is later moved or
  re-hosted). It allocates nothing when nothing changed, but it is not free: an
  idle frame costs roughly 4-6 ns per polled widget (about +28 to +43 % on a tree of
  Entry and ListBox widgets, measured). Limits: a slice is
  compared by length and first-element address, so replacing, growing or
  emptying it is seen but writing an element in place is not, and neither is
  `l.Items = append(l.Items[:0], ...)` at the same length (same backing array);
  a func field
  (`ItemRenderer`, `Render`, `CacheKey`) is compared only against nil, so setting
  or clearing it is seen but swapping one func for another is not; `Font` and
  `VirtualList.RowHeight` are not compared (`InvalidateHeights()` reports the
  latter). `MarkDirty()` is the answer to each. A child of a composite that is
  not exposed through `Children()` is not polled. `virtual.CardList` runs the
  `VirtualList` check and adds its own: `Selected`, `FetchingTop/Bottom`,
  `TopLabel/BottomLabel` and whether `Dimmed` and `CardRender` are nil are
  compared (a selection change made by its own click and key handlers reports
  itself and is not reported twice). `Dimmed` and `CardRender` are compared
  against nil only, so swapping one func for another needs `MarkDirty()`. With
  `CacheKey` set, the key must also cover `Selected`, `Dimmed` and what
  `CardRender` paints (the `CacheKey` contract): `MarkDirty()` repaints the
  list, but a row whose key did not change is repainted from its cached tile. The
  pull-to-fetch spinners now repaint as they turn: `Tick` reports
  the spinner of each active strip, and nothing else. Assigning
  `VirtualList.CacheBackground` also drops the cached row tiles, so the new
  colour is painted.
- **`ListBox`** now reports its own damage: selection, scroll, focus and the
  drag-and-drop indicator repaint without a caller-side `Invalidate`. An arrow
  key, a click or a multi-select edit that does not scroll damages only the rows
  whose highlight changed (the old and the new one), not the whole list; a move
  that scrolls, or a multi-select edit that changes more than 8 rows, still
  repaints it all. Row rectangles are computed from the current `Items`, so a
  host that edits `Items` in place must call `MarkDirty()` (or
  `Scene.Invalidate`) itself: a later selection change no longer repaints rows
  it did not touch.
- **`Table`, `TreeView` and `TreeTable`** report their own damage the same way:
  a selection move (arrow key, click, `Selected().Set`, multi-select edit)
  damages only the old and the new row, a cell edit damages its row, and scroll,
  sort, column resize, expand/collapse, row removal or reorder, focus and the
  drop indicator repaint the whole widget. Rows outside the window report
  nothing, and rectangles are cut to the widget. A host that edits `Rows`,
  `Columns` or a node's `Cells`/`Label`/`Children` in place must call
  `MarkDirty()` (or `Scene.Invalidate`) itself.
- **Row damage and tall glyphs** (`ListBox`, `TreeView`, `TreeTable`,
  `LogView`): since v0.448.0 a damaged row is padded by the room the font's
  glyphs may take outside their line box (one line height of a TrueType face,
  none for the built-in bitmap) and by what a font taller than the row sticks
  out, and costs the whole widget with a `Font` of your own, whose ink cannot
  be bounded. To make that bound hold, the pixel
  renderer cuts TrueType ink lying more than one line height (the em size, for a
  face with no line metrics) above or below its line box (very long runs of
  stacked marks).
- **`TextView`** now reports its own damage: edits, selection, scroll, focus, IME
  preview, annotations, minimap marks and font. A caret move or blink damages
  only the two caret cells (the whole view when a `RowBackground` is set; the
  `CodeEditor` below adds its two current-line bands). Since v0.442.0 an edit
  that keeps the line count damages the rows from the first changed line to the last; one that
  adds or removes lines (Enter, a joining Backspace, a multi-line paste, undo)
  damages from the first changed line to the bottom. The minimap and the
  scrollbar thumbs are added when they move. With a font other than the
  built-in bitmap, whose glyphs can leave their row, the damage takes in a
  glyph height above and below. The whole view is still repainted
  when an edit can reach further: an IME preview, a `RowBackground` or a
  `Highlighter` of your own, `CodeEditor` with `Syntax` (a line can re-colour
  later ones), the completion popup or the annotation panel open, a change of
  scroll offset, scrollbars or gutter width, a line-count change with
  `Decorations`, a selection, or a text set from outside. Since v0.444.0, with
  a painter that implements `painter.ClipBounder` (the pixel and cell painters
  do), `Draw` walks only the rows, and the minimap rows, that can show in the
  clip, so `Highlighter` and `RowBackground` are no longer called for the
  others. With a `Font` of your own, whose ink cannot be bounded, every row is
  still walked. A fallback chain's margins follow its tallest face.
- **`virtual.VirtualList`** now reports its own damage: wheel and programmatic
  scrolling, and every change to its model. Replacing one item (`Set`) whose
  row height is unchanged damages only that row; a changed height rebuilds the
  height index and damages the whole list. It has no built-in selection or
  hover; a host that keeps either calls `MarkRowDirty(i)` for the row it left
  and the row it reached (`RowRect(i)` gives the local rectangle, clipped to the
  viewport). `RowHeight` is re-read on a `Set` for the replaced row only: if it
  depends on state outside the item, call `InvalidateHeights()` after that
  state changes: it re-reads every row height, keeps the same top row (the
  offset inside it is clamped to its new height) and damages the whole list.
  After `Close()` the list still draws its current `Model`. Since v0.441.0 it
  rebuilds its height index only when the model's Revision moved or `Model` was
  reassigned, not on every read. A `RowHeight` that depends on other state
  therefore needs `InvalidateHeights()` on a closed list too.
- **`virtual.VirtualGrid`** reports its own damage too: scrolling through
  `ScrollTo`/`ScrollBy`/`ScrollByRows` or the wheel, and every model change
  (replacing one item damages only its cell). Assigning `ScrollOffset`,
  `CellSize` or `Model`, or setting or clearing `Render`, repaints the grid as
  well (through `CheckFields()`, see above); swapping one `Render` func for
  another still needs `MarkDirty()`. A direct write to `ScrollOffset` or
  `CellSize` is picked up at the next model change, which keeps the view where
  the host put it; after assigning `Model`, call `ScrollTo` so the grid anchors
  on the new model. It has no built-in
  selection or hover; a host that keeps either calls `MarkCellDirty(i)` for the
  cell it left and the cell it reached (`CellRect(i)` gives the local rectangle).
- **`CodeEditor`** reports the rest of its own damage: match highlights, the
  current-match band and the completion popup (open, close, selection, scroll,
  refresh). A caret move that does not scroll damages only the band of the line
  it left, the band of the line it reached (while `HighlightCurrentLine` is on)
  and the two caret cells: about 5 % of an 80x40 view instead of all of it.
  A `RowBackground` of your own on a CodeEditor paints over the band and makes
  a move repaint the whole view, as does a caret move while the completion
  popup is open. Behaviour change: `CodeEditor.RowBackground`
  is now nil by default (the band uses a private hook), so a host that wraps it
  (`prev := c.RowBackground; ...prev(i)`) must nil-check `prev`, and setting it
  to nil no longer hides the band: set `HighlightCurrentLine = false`. Keep the popup inside the editor bounds: an overlay drawn outside them
  is not damaged outside them.
- **`LogView`**, **`Terminal`** and **`Spreadsheet`** report their own damage.
  `LogView`: an append that does not scroll damages only the new rows (plus the
  scrollbar strip when it grows); a scroll, eviction or resize damages the whole
  view. `Terminal`: a write damages one band per changed row (first to last
  changed cell, cursor cells included), a scroll or resize the whole view, a
  selection change the cells whose highlight flipped; ink reaching past a cell
  (an italic lean, the hook of a `j`) is drawn into its neighbours, up to the
  margin `TerminalView` allows (none for the bitmap font) and inside its row, and
  each band is widened by that margin, so no glyph leaves the area that is
  damaged. `Terminal.Draw` paints nothing outside `Bounds`, also when
  `Screen().Resize` made the grid larger than the box. With a painter that is
  not a `painter.Clipper`, backgrounds, underline and strike are cut exactly at
  the edge, and a glyph whose cell or font box does not fit whole is dropped, not
  cut; ink leaning past that box (side bearings or accents of a TrueType face, or
  the host painter's own larger `Text` font) can still leave `Bounds`. A host that
  writes to
  `Screen()` directly or changes `Palette` calls `MarkDirty()` itself.
  `Spreadsheet`: `SetCell` damages the visible cells whose value changed
  (dependents included; the whole sheet past 8), a selection move the old and
  new cell and their headers, an editor keystroke the edited cell, a scroll,
  focus change or resize the whole sheet. The inline editor is sized to its
  cell when it opens and its own damage (a keystroke, a caret blink) is
  forwarded to the host by `SetDamageSink`, in the sheet's coordinates.

Rules: every call comes from the UI thread (the one that renders); embed ONE
`Damager` per widget, at the shallowest depth (a wrapper around another
reporting widget forwards `SetDamageSink`/`DamageSink`); a change of z-order
between siblings is not damaged automatically yet. `TerminalView` now reports
its own damage (one cell per write, widened on each side by the ink margin of a
non-bitmap font; each glyph is clipped to that same area). Design: go-widgets/toolkit#662.

A composite that holds several sub-widgets which report on their own (a widget
made of an `Entry` and a `Button`, say) is itself the node the scene knows, so
it must give EACH sub-widget its own sink: `sub.SetDamageSink(toolkit.OffsetSink{Parent: c, Child: sub})`
moves the sub-widget's report into the composite's coordinates and turns the
zero Rect ("the whole sub-widget") into the sub-widget's full rectangle first
(a bare offset would turn it into a size-less rectangle that the scene drops).
Handing the scene's sink to every sub-widget would report their rectangles in
the wrong coordinate space. The zero `OffsetSink{}` is "not hosted", like a
zero `Damager`: a nil `Parent` makes `Damage` a no-op and a nil `Child` reports
the whole composite. A nil interface and a nil pointer are both handled (as in
`SetDamageSink`); a nil map or func value of a type with methods is not.

The toolkit's own composites follow this rule: `FileChooser` (list, path entry),
`ColumnBrowser` (one list per column), `FileTree` (rows and in-place name editor),
`Agenda` and `AgendaSidebar` (inline editor), `Spreadsheet` and `Table` (cell editor) and
`MarkdownEditor` (source pane; the preview pane is damaged when the text
changes) embed a `Damager`, override `SetDamageSink` to attach an `OffsetSink`
to each such child, and re-attach when they create or replace one. A composite
that lists its sub-widgets in `Children()` (`Inspector`, `DatabaseEditor`,
`ForgePane`) needs none of this: the scene hosts those sub-widgets as nodes.

`SetDamageSink` normalises only a typed nil POINTER (`(*T)(nil)` wrapped in the
interface) to "no sink". A nil map, slice, func or channel wrapped in a sink
type is not detected: such a sink is the implementer's to keep valid.

## Architecture

```text
+----------------------+
| Theme                |  Palette + metrics + font ref
+----------------------+
           |
+----------------------+    +-------------------+
| Widget interface     |    | Event             |
|   Draw(rgba, theme)  |<---|   Kind: click/key |
|   HitTest(x, y)      |    |   X,Y / Code      |
|   OnEvent(ev)        |    +-------------------+
+----------------------+
           |
   +-------+-------+-------+-------+
   |               |       |       |
+--+---+        +--+--+  +-+--+  +-+--+
|Button|        |Label|  |HBox|  | ...|
+------+        +-----+  +----+  +----+
```

## License

BSD 3-Clause. See LICENSE.
