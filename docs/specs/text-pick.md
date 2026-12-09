# Text pick

This specification defines the text pick: a screen shows one text that the host picks
from a directory of content files, for example a text of the day.
Related parts: [bbt-format](bbt-format.md), [file-view](file-view.md), [list-view](list-view.md),
[menu-nav](menu-nav.md), [screens-toml](screens-toml.md) and [screen-render](screen-render.md).

The [BBT guide](bbt-guide.md) teaches this specification. Keep the guide in sync:
[bbt-guide](bbt-guide.md), section 3.

## 1. Goal

The sysop puts short texts into a directory: quotes, or short notes with a link to a full article.
A screen shows one of them. The text changes at each show, each hour, each day or each week.
An item of the screen opens the article of the text.

## 2. Concepts

- A "pick" is the key `pick` of a screen (section 3).
- The "texts" of a pick are the content files of its directory (section 4).
- The "shown text" is the text that the host picks for one show of the screen (section 6).
- The "link" of a text is its front matter key `link`: the path of a content file (section 4).

## 3. Pick

The key `pick` of the front matter is a table:

| Key | Type | Meaning |
|---|---|---|
| `dir` | string | Required. The directory of the texts: a `<path>` of [file-view](file-view.md), section 2. |
| `every` | string | Required. When the shown text changes: `"show"`, `"hour"`, `"day"` or `"week"`. Section 6. |
| `rows` | integer | Required. The rows of the pick area, from 1 to 100. Section 5. |
| `margin` | array of 2 integers | Optional. `[left, right]`: the empty cells left and right of the pick area. The default is `[0, 0]`. |

- A file screen and a list screen cannot have `pick`.
- `dir` is a literal. A token in `dir` is an error.
- `margin` has the rules of `margin` of a file screen ([file-view](file-view.md), section 3).
- A screen with `pick` has exactly one `{>pick}` (section 5).

Example `screens/main.bbt`:

```
+++
pick = { dir = "daily", every = "day", rows = 4, margin = [2, 2] }
[[item]]
key = "R"
do = "gosub read"
args = { file = "{pick.link}" }
[[item]]
key = "G"
do = "logoff"
+++
{!title}Text of the day
{>pick}

{#if item.R}{!key}R{!} Read more   {/if}{!key}G{!} Goodbye
```

## 4. Texts

- The texts are the content files of the directory `dir`, by the rules of the provider `files`
  ([list-view](list-view.md), section 4.1): the search in the session language, the entries,
  the order and the checks of each file.
- A directory without texts is an error.
- A text has the kind of its extension ([file-view](file-view.md), section 2).
- The front matter key `link` of a Markdown text ([file-view](file-view.md), section 5.1) is its link.
  The value is a `<path>` of [file-view](file-view.md), section 2, also when it is empty.
  A text without `link` has no link.
- The host loads the content file of each link, in the language of the screen set, with the checks
  of [file-view](file-view.md), section 7. A link that is not a `<path>` and an error of its file are errors.
- The host reads the texts at its load. They do not change until the next start.

Example `content/daily/telnet.md`:

```
+++
link = "articles/telnet.md"
+++
Telnet is older than you. Why does a BBS still use it? **Read more.**
```

## 5. Pick area

- `{>pick}` is the "pick area". It must be the only content of its source line.
- The pick area must be in the body of the screen: a `{>pick}` in a block, in a fragment
  or in a screen without `pick` is an error. A second `{>pick}` is an error.
- The pick area starts `left` cells after the left edge of the screen area. The area width A
  is W − `left` − `right`.
- The host lays out the shown text at the area width: a Markdown text by
  [file-view](file-view.md), section 5, a plain text or a source by [file-view](file-view.md), section 6.
- The pick area gives exactly `rows` rows: the first `rows` rows of the layout,
  then empty rows up to `rows`. An empty row and a margin cell are spaces in `normal`.
- A text that gives more than `rows` rows at W = `min` of the width limits
  ([bbt-format](bbt-format.md), section 6.1) is an error.

## 6. Choice

The host picks the shown text at each show of the screen: each time the session shows the screen
of a frame ([menu-nav](menu-nav.md), section 5), also after `back`, `top`, `theme` and `lang`.

- `"show"`: a random text. With more than one text, it is not the last shown text of this pick
  in the session.
- `"hour"`, `"day"` and `"week"`: the text of the current "period". A period is an hour, a day
  or a week of the clock in the time zone `[screen] zone` ([screens-toml](screens-toml.md), section 3.1).
  A week starts on Monday at 00:00. In one period, each session shows the same text.
  An hour is a real hour: a change to summer time skips no period, and an hour that the clock
  shows two times at the end of summer time is two periods.
- The texts of the periods go in "cycles": in each cycle of N periods, with N texts, each text shows
  in one period. The order of each cycle is random. A text does not show in two periods in a row
  when N > 1.
- The order depends only on the cycle, the directory and the texts: a restart keeps it.
  A new text, a removed text and a new name change the order.

## 7. Fields

| Path | Type | Value |
|---|---|---|
| `pick.title` | string | The title of the shown text: the rule of `file.title` ([file-view](file-view.md), section 3.4). |
| `pick.link` | string | The link of the shown text, else empty. |

- The fields of this section are valid only in a screen with `pick`.
- The values follow [bbt-format](bbt-format.md), section 4.3.
- An `args` value of an item can be exactly one token `{pick.title}` or `{pick.link}`
  ([bbt-format](bbt-format.md), section 8.5). Its values at load are the values of the field
  of each text, except an empty value.
- An item with such a value is enabled only when the field of the shown text is not empty.
  So the item of a link exists only on a text with a link.

## 8. `velourbbs preview`

- The preview picks the text by section 6 with its fixed clock
  ([live-screen](live-screen.md), section 7). For `"show"`, the random source has the seed `(1, 2)`.

## 9. Errors

`velourbbs check` ([screen-render](screen-render.md), section 3.1) reports these errors:

- `pick` in a file screen or in a list screen;
- a missing `dir`, `every` or `rows`, an unknown key, a token in `dir`, an invalid `<path>`,
  an unknown `every`, `rows` out of its range, and an error of `margin`;
- a missing directory, an entry that is not a directory, and a directory without texts;
- an error of a text, a `link` that is not a `<path>`, and an error of the file of a link.
  A text with an error of its link gives no value of `{pick.link}`;
- a text that gives more than `rows` rows at the min width;
- a screen with `pick` without `{>pick}`, and each error of `{>pick}` of section 5;
- a `pick.*` field or a `{pick.<field>}` value in a screen without `pick`.

An error of a text or of a link has the position of the key path `pick`
([screen-render](screen-render.md), section 3.1) and names the text:

```
screens/main.bbt:2:8: pick: text "daily/telnet.md": link: content file "articles/telnet.md" does not exist
screens/main.bbt:2:8: pick: text "daily/long.md" gives more than 4 rows at width 64
```

## 10. Code

| Package | Content |
|---|---|
| `internal/bbt` | The key `pick`, the pick area, the load of the texts and the checks. |
| `internal/screen` | The pick model, the fields and the render of the pick area. |
| `internal/menu` | The choice of the shown text and the items with `{pick.<field>}`. |

## 11. Acceptance

- A test covers each error of section 9.
- A test shows the pick area with a short text and with a text of exactly `rows` rows.
- A test covers the choice: two sessions in one day show the same text, the next day shows
  another text, a cycle shows each text once, and `"show"` does not repeat the last text.
- A test covers a link item: it is enabled on a text with a link and opens the file of the link,
  and it is disabled on a text without a link.
