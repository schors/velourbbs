# Home BBS

This specification defines the home BBS of Velour: the station that shows the product,
its guides, its features and how the station is made.
The files of `station/` define its screens and texts.
Related parts: [brandbook](../brand/brandbook.md), [session-language](session-language.md)
and [example-style](example-style.md).

## 1. Goal

The home BBS is a live station and the site of the product. It follows the brandbook.
Each screen uses only what the engine can do now.
Lamp stays the example BBS of the guides ([example-style](example-style.md)).

## 2. Files

| Path | Content |
|---|---|
| `station/` | The BBS directory of the home BBS ([bbs-toml](bbs-toml.md), section 2). |
| `station/bbs.toml` | `[bbs] name = "Velour"` and `[store] path = "data/velourbbs.jsonl"`. No other keys. |
| `station/data/` | The directory of the data file. Not in git. The deploy makes it a symlink ([release-deploy](release-deploy.md), section 4.5). |
| `station/screens/` | The common screens, `screens.toml` and the screens of each language in `<lang>/`. |
| `station/content/<lang>/features.md` | The features text (section 4). |
| `station/content/<lang>/inside/` | The texts of the section Development (section 4). |
| `station/content/<lang>/daily/` | The notes of the day of the menu (section 3). |
| `station/content/<lang>/guide` | A relative symlink to `../../../docs/guide/<lang>`. It keeps one copy of the guides. |
| `cmd/velourbbs/testdata/station/` | The golden cell dumps of section 5. |

`<lang>` is `ru`, `en` or `lt`.

## 3. Screens

- One BBS directory holds all languages ([session-language](session-language.md)).
  The common entry `main` sets the language with `gosub <lang>/menu`.
  The screens of `screens/<lang>/` have the same items in each language.
- A screen of a language stays in its language: no item names a language
  (`lang`, `goto <lang>/`, `gosub <lang>/`), and no file argument has a language directory.
- The texts follow the copy rules of the brandbook, section 7, for their language.
- Each screen has one layout for 80 and 132 columns. Each screen except a file screen
  also has one layout for 24 and 43 rows. `[screen]` has `width = [68, 108]`, `align = "center"` and `gutter = 6`.
  A source line starts with 2 spaces, and a row with a stretch token ends with 2 spaces.
  So the column is 8 to 71 at 80 columns and 14 to 117 at 132, counted from 0,
  as in the grid of the brandbook, section 5.
- Stretch tokens give the rules, the dot leaders and the right edge of the key rows.
  A spacer line above the footer takes the free rows ([bbt-format](bbt-format.md), section 6.6).
- On each screen with a header except a file screen, a block with `term.rows >= 43`
  gives the empty row above the kicker.
  On each screen with keys, a block with `term.rows >= 25` gives the empty row below the keys.
  So, counted from 1, the kicker is at row 5 at 80x24 and 80x25 and at row 6 at 132x43.
  The keys are at row 23 at 80x24 and 80x25 and at row 41 at 132x43.
- The menus have the sections "Документация" / "Documentation" / "Dokumentacija"
  and "Разработка" / "Development" / "Kūrimas", and the screen `about`.
  The screens `inside` and `inside-read` are the screens of Development.
  The gem of Documentation is `emer`, of Development `ameth`, of `about` `gold`.
- Each screen of a language has the header of the brandbook, section 2.
  The header names the three items of the menu: the two sections and `about`
  ("О станции" / "About the station" / "Apie stotį"). On a section screen and on `about`,
  the current item is `white` and the others are `dim`. On the menu, all three are `dim`.
  The signature line of the menu ends in `B B S`, of `about` in the gem `gold`.
- The menu has the kicker "Разделы" / "Sections" / "Skyriai" in `gold` above its items.
  `Esc` of a screen that goes back to the menu is "К разделам" / "To sections" / "Į skyrius".
- The common screens have the logotype: `_logo-132` with `term.cols >= 132 and term.rows >= 43`,
  else `_logo-80`. `main` has one `sweep` with `peak = "g0"` for each logotype fragment
  ([live-screen](live-screen.md), section 6.8). The sweep has no `at`: the light runs over the letters
  and the signature line.
- Each screen with a header has one `sweep` with `peak = "g0"` over the header row
  and the signature line: `at = [1, 2, 108, 2]`, `delay = 10`, `delay_spread = 8`,
  `every = 45` and `spread = 20`.
- Each screen with a footer hairline includes it from a fragment: `_foot` for a bare line,
  `_foot-list` with the page of a list, `_foot-file` with the page of a file.
  The screen has a second `sweep` with `peak = "g0"`, `in` of that fragment and no `at`,
  with the timing of the header sweep. The menu has no hairline.
- Each screen with a header ends its key row with `{clock}` in `dim`, flush with the right edge
  of the column. On a file screen, `Esc` stays at the right: 4 spaces before the clock.
  `main` has no clock: its key row has no space for it at 80 columns.
- The area line of a file screen is `  {>file}  `: 2 spaces before and after the token.
  So its text column is 8 to 71 at 80 columns
  and 14 to 117 at 132.
- With `term.ambiguous` 2, `main` shows a hint in each language in place of the greeting:
  the screens break, and the setting for one cell in the common terminals.
  The hint follows the layout rules above. Each row of the hint fits 80 columns
  also when each character of East Asian width A, Cyrillic included, takes two cells.
- The guides and the features text are texts. The station shows each part of a guide
  as one file through the symlink. It does not copy the parts.
- The lists of guide parts use the provider `files`, so `README.md` is the first row.
  The footer hairline of a list shows its page when the list has more than one page.
- The reading screen `read` of Documentation and `inside-read` of Development show
  the argument `title` in their kicker: the name of the guide, `Velour` for the features text,
  or the name of the text of Development.
- The menu shows a note of the day below the sections ([text-pick](text-pick.md)): `pick` with
  `dir = "daily"`, `every = "day"` and `rows = 3`, after one empty row.
  The row above the note has the kicker "Заметка дня" / "Note of the day" / "Dienos pastaba" in `gold`,
  the title of the note in `ctl` and, at the right edge, `Enter` "Читать" / "Read" / "Skaityti".
- The note is in a window with side borders: the area line `  {!frame}│{!}  {>pick}  {!frame}│{!}  `
  ([bbt-format](bbt-format.md), section 6.7). The window has no top or bottom line.
  The left border is at the left edge of the column, the right border at its right edge.
  Each of the 3 rows has both borders, also an empty row. The text is 2 cells from each border:
  columns 11 to 68 at 80 columns and 17 to 114 at 132.
- `content/<lang>/daily/` has one note for each text of Development: one fact of the text in at most 3 rows
  at 80 columns. The front matter of a note has the `title` of its text in `inside` and the `link` to the text.
  `Enter` opens the text in `inside-read`.
- `inside-read` has the argument `from`: `menu` from the note, `inside` from the list.
  Its `Esc` is "К разделам" / "To sections" / "Į skyrius" with `menu`, else "К списку" / "To list" / "Į sąrašą".
- The screen `about` shows the repository address, the session and BBS fields
  and each `term.*` value that the probe detects. `session.online`, `bbs.sessions`
  and `bbs.uptime` are live fields ([live-screen](live-screen.md), section 3). `term.type` and `term.name` are
  fixed-width fields of 36 cells, so each of their rows fits the column of 64 cells
  and the screen fits 24 rows.
- The station facts (the SysOp name, the address, the port) come from the operator.
  The screens do not invent them.
- The theme gives the colours of the brandbook in each colour depth. The style names are
  the role names of the brandbook. The ground covers the whole terminal: `fill = "spaces"`.

## 4. Features text and Development texts

- `content/<lang>/features.md` lists what the engine can do now, in short paragraphs.
  It names no feature that is not in a specification of `docs/specs/`.
- A `dev` issue that adds or changes a feature that a user or a sysop sees updates
  this file in each language.
- `content/<lang>/inside/` tells how Velour works and why, in the order of a session.
  The menu gives the texts with the keys `1`–`9` and `0`:
  `go.md` (the language, the libraries and the own code, [host-language](host-language.md)),
  `connect.md` (the listener, the PROXY protocol and the limits),
  `telnet.md` (the options and the parser), `probe.md` (the terminal queries and the terminal values),
  `output.md` (the output of pages and updates, and the key decoder),
  `screens.md` (the BBT format, the theme, the live screen, the languages and the check),
  `texts.md` (the Markdown view and the art import), `data.md` (the data file),
  `deploy.md` (the release and the deploy, [release-deploy](release-deploy.md))
  and `process.md` (the development flow and the station tests).
- Each text except `go.md` has the sections "What it does", "How", "What it gets" and "Limits",
  in the language of the text. In "How", each protocol and format has the bytes
  that Velour sends and gets, and a link to its standard.
- `go.md`, `process.md` and the menu of Development give the link to the repository.
  Each fact comes from the repository or from a linked standard.
  A plan comes from a decision of the operator in an issue.
  The texts name no host, address or port.
- A change of the station, of `docs/dev-flow/` or of the deploy that makes a fact
  of a Development text wrong updates the text in each language.

## 5. Acceptance

- A Go test in `cmd/velourbbs` runs `velourbbs check` in `station/`. It gives no output.
- The test compares the `velourbbs preview` cell dump of each screen at 80x24 and at 132x43
  with 256 colours with its golden file `cmd/velourbbs/testdata/station/<screen>-<size>-256.dump`.
  `<screen>` is a common screen, `<lang>-<name>` with `--set session.lang=<lang>`,
  or `main-ambiguous`: `main` with `--set term.ambiguous=2`.
- The test compares the output of `velourbbs preview main` with `--keys +750ms,+250ms,+500ms,+1500ms`
  at 80x24 and at 132x43 with 256 colours with its golden file
  `cmd/velourbbs/testdata/station/main-sweep-<size>-256.dump`. It shows the sweep over the logotype.
- The test compares the output of `velourbbs preview docs --set session.lang=ru`
  with `--keys +12250ms,+500ms,+2000ms,+750ms,+1500ms` at 80x24 and at 132x43 with 256 colours
  with its golden file `cmd/velourbbs/testdata/station/ru-docs-sweep-<size>-256.dump`.
  It shows the sweep over the footer hairline, then the sweep over the header row and the signature line.
- The test compares the output of `velourbbs preview about --set session.lang=<lang>` with `--keys +2s`
  for each language at 80x24 and at 132x43 with 256 colours with its golden file
  `cmd/velourbbs/testdata/station/<lang>-about-live-<size>-256.dump`. It shows the ticks of the live fields.
- The test compares the output of `velourbbs preview menu --set session.lang=<lang>` with `--keys ENTER,ESC`
  for each language at 80x24 and at 132x43 with 256 colours with its golden file
  `cmd/velourbbs/testdata/station/<lang>-menu-note-<size>-256.dump`. It shows the note of the day,
  its text in `inside-read` and the menu again.
- The test has no other cases.
- The station tests use a guide fixture in place of `content/<lang>/guide`.
  An edit of `docs/guide/` does not change their result.
- Tests check the same items in `screens/<lang>/` of each language, the guide symlinks,
  the title of each reading item, and the title and the link of each note of the day.
