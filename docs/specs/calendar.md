# Calendar

This specification defines the calendars of a BBS: the definitions files that the sysop adds,
the date and the time of day that the host computes from them, their fields and the day strip.
Related parts: [screens-toml](screens-toml.md), [bbt-format](bbt-format.md), [live-screen](live-screen.md),
[session-language](session-language.md), [screen-render](screen-render.md) and the [brandbook](../brand/brandbook.md).

## 1. Goal

The sysop adds a calendar of the format of [ladoga-calendar](https://github.com/schors/ladoga-calendar):
the sysop puts its definitions file into `screens/` and names it in `screens/screens.toml`.
A screen shows the date and the time of day of this calendar, the sun times and a strip of the day.
The host computes all of it for the current time. It does not read the precomputed data of the calendar.

Example: a calendar `ladoga` on 24 November 2026 at 22:34 in Moscow.

```
{ladoga.date_full}
{ladoga.pora live}, {ladoga.hour_short live}
{>ladoga.strip}
```

```
В четвёртый день Тёмной воды, в лето 1274-е.
Первый сон в шхерах, Н05
Восход 09:15        Закат 16:09                                    09:17
█████▓▓▓▓▓██████▓▓▓▓▓░░░░░░░░░░░░░▒▒▒▒▒▒▒▒▒▒▒▒░░░░░░░░░░░░░▒▒▒▒▒▒▒▒▒▒▒▒▒
                                       ▲ 22:34 · Первый сон в шхерах
```

The examples of this specification use the sun times of the data of the reference (section 2).

## 2. Concepts

- A "definitions file" is a JSON file of the format of ladoga-calendar, as its file `ladoga-definitions.json`.
  It has the holidays, the phrase templates, the number words, the era, the time zone, the reference place
  and the names of the time of day, in one language.
- The "reference" is ladoga-calendar at the commit `d868d667ed5384dbdd50c0f4b51c5a0627e991f6`
  (2026-11-25, `schema_version` 4.2.0, `calendar_version` 2.4.0):
  - "[LC]" is its `docs/ladoga-calendar.md`;
  - "[LT]" is its `docs/ladoga-time.md`;
  - the "generator" is its `scripts/build_calendar.py` and `scripts/ladoga_time.py`.
    It is the target implementation: for the same date and the same sun times, the host gives the same text.
- A "calendar" is one table `[calendar.<name>]` of `screens/screens.toml` (section 3):
  one or more definitions files of one calendar, one for each language.
- The "place" is a latitude and a longitude in degrees. The "zone" is a time zone.
  A calendar has one place and one zone (section 3).
- The "instant" is the time that the host computes the values for: the time of the show,
  or of a tick ([live-screen](live-screen.md), section 4). The host cuts it to whole milliseconds.
- The "date" `D` of an instant is its civil date in the zone of the calendar.
  `D−1` and `D+1` are the civil dates before and after `D`, not 24 hours away.
- The "range" is the dates from 2000-01-01 to 2099-12-31. The load checks each date of the range.
  For an instant with a date outside the range, each field of the calendar is empty,
  and each row of a strip area is empty.
- The "sun times" of a date are its sunrise, its solar noon and its sunset (section 6).

## 3. Settings

Each table `[calendar.<name>]` of `screens/screens.toml` adds one calendar.
[screens-toml](screens-toml.md), section 3.6, has its keys: `files`, `lang`, `place` and `zone`.

- Each file of `files` is a definitions file of the calendar (section 4).
  The language search of [session-language](session-language.md), section 4, does not apply to it.
- The load of the screens reads only the files of [bbt-format](bbt-format.md), section 2.
  So a definitions file can be in `screens/`.
- The "place" of the calendar is `place`, else `time.reference_location` of the files:
  `latitude_deg` and `longitude_deg`. The "zone" of the calendar is `zone`, else `timezone` of the files.
- The rules of `place` and `zone` ([screens-toml](screens-toml.md), section 3.6) apply to the place
  and the zone from the files too. An error of a value from the files has the position of the file (section 12).
- The host loads the zone with the Go function `time.LoadLocation`.
  It does not read the zone file of the calendar (`time.timezone_file`).
- The sun must rise, culminate and set in each date of the range at the place
  in the zone, in this order, in the date (section 6). Else it is an error of `place` when the table sets it,
  else of `zone` when the table sets it, else of the file.
  Example: a place at the longitude 170 with the zone `UTC` gives sunrises before the midnight.
- With a place that is not the reference place, the names of the time of day stay.
  Example: "Утро на Неве" at a BBS in Berlin.

Example:

```toml
[calendar.ladoga]
files = ["ladoga.json", "ladoga-en.json"]
lang = "ru"
# place = [52.52, 13.40]
# zone = "Europe/Berlin"
```

## 4. Definitions file

### 4.1. Load

- The file is UTF-8 JSON (RFC 8259), at most 1 MB. A BOM is an error.
- The host reads the keys of section 4.2 and ignores each other key.
  So a new minor version of the format, which adds keys, loads.
- The host reads the files at its load. They do not change until the next start.

### 4.2. Keys

| Key | Use |
|---|---|
| `schema_version` | The major version must be `4`. |
| `calendar_id` | The id of the calendar. |
| `language` | The language of the file: a language code ([session-language](session-language.md), section 2). |
| `timezone` | The default zone (section 3). |
| `era.year_offset`, `era.year_phrase_template` | The year of the era (section 7). |
| `formatting.anchor_selection`, `.tie_breaker`, `.candidate_year_offsets` | Must be `"nearest"`, `"past_then_holiday_order"` and `[-1, 0, 1]`. |
| `formatting.day_phrases`, `.short_phrases`, `.text_template`, `.full_text_template`, `.numbers` | The date phrases (section 7). |
| `holidays[]`: `id`, `month`, `day`, `name`, `short_name`, `name_genitive`, `on_day_phrase`, `after_kind` | The holidays, in order. |
| `time.reference_location.latitude_deg`, `.longitude_deg` | The default place (section 3). |
| `time.solar_events`, `time.clock`, `time.relative` | Must have the values of the reference file (below). |
| `time.poras`, `time.periods`, `time.event_names`, `time.hour_words`, `time.part_words`, `time.templates` | The time of day (section 8). |

The values of `time.solar_events`, `time.clock` and `time.relative`, as in the reference file.
A float is equal when it gives the same IEEE 754 double: `-0.8333333333333334` is −50/60.

```json
"solar_events": {"sunrise_set_altitude_deg": -0.8333333333333334, "altitude_kind": "geometric_solar_center",
                 "additional_refraction": false, "solar_noon_kind": "upper_meridian_transit",
                 "timestamp_timezone": "UTC", "timestamp_precision": "second",
                 "rounding": "nearest_second_ties_toward_future"},
"clock": {"day_hours": 12, "night_hours": 12, "hours_per_pora": 3,
          "interval_bounds": "start_included_end_excluded",
          "local_boundary_rounding": "up_to_whole_second"},
"relative": {"events": ["sunrise", "solar_noon", "sunset"], "candidate_day_offsets": [-1, 0, 1],
             "selection": "nearest", "tie_breaker": "past", "display_unit": "hour",
             "rounding": "nearest_hour_half_up", "near_minutes": 15, "soon_minutes": 60}
```

These keys name the rules. The rules themselves are sections 7 and 8.
Another value names a rule that the host does not know, so it is an error.

### 4.3. Checks

The host checks each file as the generator checks it ([LC], section 10, and [LT], section 16,
for the parts that the host reads):

- An object has each key once.
- Each key of section 4.2 exists and has its JSON type. A text is a non-empty string.
- `holidays` is not empty. Each `id` is unique. `month` and `day` give a date of a common year,
  so 29 February is an error. Two holidays cannot have the same date.
  `after_kind` is `"after"` or `"own_day"`.
- `formatting.day_phrases` and `formatting.short_phrases` have exactly the keys `on_day`, `eve`, `next_day`,
  `before`, `after` and `own_day`.
- The keys of `formatting.numbers` are decimal numbers from 2. Each entry has `cardinal`, `days_word` and `ordinal`.
- `time.poras` has 8 poras: 4 with `period` `"day"`, then 4 with `"night"`, with `first_hour` 1, 4, 7 and 10
  in each period. Each has `short_name`, `name`, `name_genitive`, `phrase`, `short_phrase` and `short_genitive`.
- `time.periods` has `day` and `night`, each with `adjective` and `letter`.
  `time.event_names` has `sunrise`, `solar_noon` and `sunset`, each with `name`, `genitive` and `near_phrase`.
- `time.hour_words` has the keys `1` to `12`. `time.part_words` has the keys `1` to `3`.
- A template uses only its placeholders (section 4.4).
- A text of `time.poras`, `time.periods`, `time.event_names`, `time.hour_words` and `time.part_words`
  has no placeholder. The generator replaces the placeholders of a time template one after another,
  so a placeholder in such a text would give a different text. The generator accepts such a file. The host does not.
- Each date of the range has its phrases (section 7). Example: a date that needs
  `formatting.numbers` `"14"` without this key is an error.

Between the files of one calendar:

- Each file has the same `calendar_id`. Each `language` is unique.
- Each file has the same `timezone`, `time.reference_location`, `era.year_offset`
  and the same holidays: `id`, `month`, `day` and `after_kind`, in the same order.
  So each language gives the same dates. The texts can differ.

### 4.4. Templates

A placeholder is `{<name>}` with `<name>` of `[A-Za-z0-9_]+`. The host replaces it with the value.
Each other character stays. A value is not a template: a `{` in a value stays.

| Template | Placeholders |
|---|---|
| `era.year_phrase_template` | `era_year` |
| `formatting.day_phrases.*` | `name`, `short_name`, `name_genitive`, `on_day_phrase`, `cardinal`, `days_word`, `ordinal` |
| `formatting.short_phrases.*` | `name`, `short_name`, `name_genitive`, `on_day_phrase`, `era_year`, `count`, `day_number` |
| `formatting.text_template` | `day_text` |
| `formatting.full_text_template` | `day_text`, `year_phrase` |
| `time.templates.seasonal` | `hour`, `period_adjective` |
| `time.templates.seasonal_short` | `period_letter`, `hour_2d` |
| `time.templates.pora_part` | `part_word`, `pora_short_genitive` |
| `time.templates.relative_before`, `.relative_after` | `duration`, `event_genitive` |
| `time.templates.relative_soon_before`, `.relative_soon_after` | `event_genitive` |
| `time.templates.relative_near` | `near_phrase` |
| `time.templates.full_text` | `day_text`, `year_phrase`, `pora_short_phrase` |

- Each template of the table exists. `formatting.day_phrases` and `.short_phrases` have each key of section 4.3.
- A number in a value is in decimal: `era_year`, `count`, `day_number` and `hour`. `hour_2d` has 2 digits.

## 5. Language

The host gives the values of a calendar in one language, for each show of a screen:

1. the file with the session language ([session-language](session-language.md), section 5);
2. else the file of `lang`;
3. else no file. Each field of the calendar is empty, and each row of a strip area is empty.

## 6. Sun

The host computes the sun times of a date `D` at the place in the zone, with the low-precision formulas
of Meeus, "Astronomical Algorithms", chapter 25, as `sun_position` and `reference_sun_events`
of `scripts/check_calendar.py` of the reference compute them:

1. `t` is the time in Julian centuries of UT from J2000.0. The formulas use UT in place of TT.
2. The sun gives its declination δ and its right ascension α (Meeus, chapter 25, with the correction of
   the apparent longitude: −0.00569° − 0.00478° · sin Ω, and the obliquity 23.439291° − 0.0130042° · t + 0.00256° · cos Ω).
   The sidereal time is the mean sidereal time at Greenwich: 280.46061837° + 360.98564736629° · (JD − 2451545).
3. The hour angle is the sidereal time plus the longitude minus α, in the range [−180°, 180°).
4. The solar noon: start at 12:00 of `D` in the zone. Do 5 Newton steps: subtract the hour angle
   divided by 360.98564736629° per day.
5. The sunrise and the sunset: start at the solar noon. Do 8 Newton steps to the hour angle −H₀ for the sunrise
   and +H₀ for the sunset, where cos H₀ = (sin h₀ − sin φ · sin δ) / (cos φ · cos δ), with δ at the step,
   the latitude φ and h₀ = −50′. The rate is the rate of step 4.
6. The host rounds each time to the whole second: ½ second goes to the later second.

- The reference computes its data with Astronomy Engine. These formulas differ from that data by about 6 s
  at most at the reference place ([LT], section 16). So a pora can change some seconds earlier or later
  than in the data of the reference.
- |cos H₀| > 1 means a polar day or a polar night. The rule of section 3 excludes it
  for each date of 2000–2099 at load.

## 7. Date

The rules are [LC], sections 4 to 6.

1. The "anchor" of `D`: each holiday of the years of `D` − 1, `D` and `D` + 1. The anchor is the one
   with the least |`D` − holiday| in days. On a tie, the holiday before `D`, then the first in `holidays`.
2. The "offset" `o` is `D` − anchor in days.
3. `era_year` is the year of `D` plus `era.year_offset`. `year_phrase` is `era.year_phrase_template`.
4. `day_text` is the template of `formatting.day_phrases`, with the texts of the anchor:

   | `o` | Template | Number |
   |---|---|---|
   | 0 | `on_day` | — |
   | −1 | `eve` | — |
   | +1 | `next_day` | — |
   | ≤ −2 | `before` | `numbers[|o|]` |
   | ≥ 2, `after_kind` `"after"` | `after` | `numbers[o]` |
   | ≥ 2, `after_kind` `"own_day"` | `own_day` | `numbers[o + 1]` |

5. `text` is `text_template`. `full_text` is `full_text_template`.
6. `short` is the template of `formatting.short_phrases`, with `count` = |`o`| and `day_number` = `o` + 1:

   | `o` | Template |
   |---|---|
   | 0 | `on_day` |
   | −1 | `eve` |
   | ≤ −2 | `before` |
   | +1, `after_kind` `"after"` | `next_day` |
   | ≥ 2, `after_kind` `"after"` | `after` |
   | ≥ 1, `after_kind` `"own_day"` | `own_day` |

## 8. Time of day

The rules are [LT], sections 9 to 11. The host computes in milliseconds.

1. The "period" of the instant:
   - before the sunrise of `D`: the night from the sunset of `D−1` to the sunrise of `D`;
   - before the sunset of `D`: the day from the sunrise of `D` to the sunset of `D`;
   - else: the night from the sunset of `D` to the sunrise of `D+1`.
   The start is in the period. The end is not.
2. `length` is the end minus the start. `elapsed` is the instant minus the start.
   `hour_index` is ⌊12 · `elapsed` / `length`⌋, from 0 to 11.
3. The "seasonal hour" is `hour_index` + 1. The pora is the pora of the period with the index ⌊`hour_index` / 3⌋.
   The "part" is `hour_index` mod 3 + 1.
4. The "event" for the relative text: of the 9 sun times of `D−1`, `D` and `D+1`, the one nearest to the instant.
   On a tie, the earlier one. `delta` is the instant minus the event.
5. `minutes` is (|`delta`| + 30 s) / 60 s, rounded down. The relative text:
   - `minutes` < 15: `relative_near`;
   - `minutes` < 60: `relative_soon_before` when `delta` < 0, else `relative_soon_after`;
   - else: `relative_before` or `relative_after` with `duration` = `hour_words[(minutes + 30) / 60]`, rounded down.
   At a latitude of at most 65°, the nearest event is less than 12 hours away. So `hour_words` has each word.

## 9. Fields

A calendar `<name>` adds the fields `<name>.*` to the registry ([bbt-format](bbt-format.md), section 4.1).
Each field is a string.

| Field | Value | Example |
|---|---|---|
| `<name>.date` | `text` (section 7). | `В четвёртый день Тёмной воды.` |
| `<name>.date_full` | `full_text`. | `В четвёртый день Тёмной воды, в лето 1274-е.` |
| `<name>.date_short` | `short`. | `4-й д. Тёмной воды · лето 1274` |
| `<name>.pora` | `name` of the pora (section 8). | `Первый сон в шхерах` |
| `<name>.pora_short` | `short_name` of the pora. | `Первый сон` |
| `<name>.part` | `time.templates.pora_part` with `part_word` = `part_words[part]` and `pora_short_genitive` = `short_genitive` of the pora. | `Второй предел первого сна` |
| `<name>.hour` | `time.templates.seasonal` with `hour` = the seasonal hour and `period_adjective` = `adjective` of the period. | `5-й ночной час` |
| `<name>.hour_short` | `time.templates.seasonal_short` with `period_letter` = `letter` of the period and `hour_2d`. | `Н05` |
| `<name>.relative` | The relative text. The event gives `event_genitive` = `genitive` and `near_phrase`. | `Через шесть часов после заката` |
| `<name>.full` | `time.templates.full_text` with `day_text`, `year_phrase` and `pora_short_phrase` = `short_phrase` of the pora. | `В четвёртый день Тёмной воды, в лето 1274-е, в первый сон.` |
| `<name>.sunrise` | The sunrise of `D` in the zone, `hh:mm`, rounded to the nearest minute. ½ minute goes up. | `09:15` |
| `<name>.noon` | The solar noon of `D`, in the same form. | `12:42` |
| `<name>.sunset` | The sunset of `D`, in the same form. | `16:09` |

- The host takes the values at the instant of each show, with the session fields
  ([session-fields](session-fields.md), section 2). The values follow [bbt-format](bbt-format.md), section 4.3.
- A rounded sun time at 24:00 gives `00:00`.
- Each field of this section is live: the mark `live` gives a slot that ticks ([live-screen](live-screen.md), section 3).
- The "largest width" of a field is the most cells of its value for each date of the range
  and each pora, part, seasonal hour and relative text, in each file of the calendar.
  The sun fields have 5 cells.

## 10. Day strip

### 10.1. Strip area

`{><name>.strip}` is the "strip area" of the calendar `<name>`: an area token of
[bbt-format](bbt-format.md), section 6.7. The area is 3 rows of the area width A.

- A strip area can be in the body, in a block and in a fragment. A screen can have more than one.
- An unknown calendar is an error: `screens/main.bbt:4:1: {>moon.strip}: unknown calendar "moon"`.
- The narrowest area width must be at least 24. Else it is an error:
  `screens/main.bbt:4:1: {>ladoga.strip}: the area width is 20 at the width 40; the strip needs 24`.

### 10.2. Rows

The strip shows the "solar day" of the instant: from the last sunrise at or before the instant
to the next sunrise after it. `S` is its start and `L` is its length, in milliseconds.
The "cell" of a time `t` of the solar day is ⌊(`t` − `S`) · A / `L`⌋, from 0 to A − 1.
A sun time in a row is `hh:mm`, rounded as in section 9. The time of the instant is `hh:mm`, cut to the minute.

1. The "sun row":
   - The "sunrise text" is `name` of the event `sunrise` with the first letter in upper case,
     a space and the time of `S`. It starts at cell 0. When it is longer than A, it is cut at the end.
   - The "sunset text" is the same form for the sunset of the solar day. Its start is the cell of the sunset,
     but at least the width of the sunrise text plus 1. When the text then ends after cell A − 1,
     its start is A minus its width. When the start is then less than the width of the sunrise text plus 1,
     the row has no sunset text.
   - The time of the next sunrise ends at cell A − 1 when it has one space after the sunset text at least.
     Else the row has no such time.
2. The "bar": cell `i` shows the pora at `S` + `L` · (2`i` + 1) / (2A), the middle of the cell, by section 8.
   The day poras 1 and 3 are `█`, the day poras 2 and 4 are `▓`.
   The night poras 1 and 3 are `░`, the night poras 2 and 4 are `▒`.
3. The "mark row": T is the text `hh:mm · <pora>` with the time of the instant and `name` of its pora.
   C is the cell of the instant.
   - When C + 2 + the width of T ≤ A: `▲` at C, a space and T.
   - Else when C ≥ the width of T + 1: T, a space and `▲` that ends at C.
   - Else `▲` at C, a space and T, cut at the end of the area.

The day strip of section 1 has A = 72. The solar day is from 09:14:54 on 24 November to 09:17:11 on 25 November,
so `L` is 24 h 2 min 17 s. The sunset at 16:09:29 is at cell 20. The instant 22:34 is at cell 39.
The day takes 21 cells, the night 51.

### 10.3. Styles

| Cells | Style |
|---|---|
| The day cells of the bar | `strip_day` |
| The night cells of the bar | `strip_night` |
| `▲` | `strip_mark` |
| The texts of the sun row and of the mark row | `strip_text` |
| Each other cell | `normal` |

- The four styles are names of the base theme ([screens-toml](screens-toml.md), section 3.2).
  Their defaults: `strip_day = "11"`, `strip_night = "4"`, `strip_mark = "15"`, `strip_text = "7"`.
- After the area line, the style is the style at the end of the right part ([bbt-format](bbt-format.md), section 6.7).

### 10.4. Live strip

- A strip area makes the shown page a live page ([live-screen](live-screen.md), section 2).
- Each tick renders the 3 rows of each strip area again at the instant of the tick and writes the changed cells
  into the base ([live-screen](live-screen.md), section 4).

## 11. `velourbbs preview`

- The instant is the time of `bbs.time` ([session-fields](session-fields.md), section 4):
  2006-01-02 15:04:05 in `[screen] zone`, or UTC with `Local`. A wait of `--keys` moves it
  ([live-screen](live-screen.md), section 7).
- `--set <name>.<field>=<value>` replaces the value of a field of section 9.
  The value has the rules of a string field. A strip area keeps the instant.
- `--set bbs.time` does not change the instant.

## 12. Errors

The errors have the form of [screen-render](screen-render.md), section 3.1.
An error of an element of `files` has the position of the element.
A syntax error of a definitions file has its row and column.
Each other error of a definitions file has the position 1:1 and starts with the JSON path.

```
screens/screens.toml:12:10: calendar.ladoga.files[0]: no file "ladoga.json"
screens/screens.toml:14:8: calendar.ladoga.lang: no file with the language "en"
screens/screens.toml:15:9: calendar.ladoga.place: the latitude 70 is out of the range from -65 to 65
screens/screens.toml:16:8: calendar.ladoga.zone: the sunrise of 2000-01-01 is not in the date
screens/ladoga.json:1:1: schema_version: version "5.0.0" is not 4.x
screens/ladoga.json:1:1: time.clock.day_hours: 10 is not 12
screens/ladoga.json:1:1: time.reference_location.latitude_deg: 67.5 is out of the range from -65 to 65
screens/ladoga.json:1:1: time.part_words.1: a placeholder in a text
screens/ladoga.json:1:1: holidays[3].day: 29 February is not a date of each year
screens/ladoga.json:1:1: formatting.numbers: no number 14 for 2031-07-02
screens/ladoga-en.json:1:1: holidays[2].month: differs from screens/ladoga.json
```

## 13. Code

| Package | Content |
|---|---|
| `internal/calendar` | The definitions file, its checks, the sun of section 6, the date of section 7, the time of day of section 8, the values of the fields, their largest widths and the rows of the strip. It has no I/O and takes the instant as a value. |
| `internal/config` | `[calendar.<name>]`, the read of the files, the check of the place, the width of a value and the values of the calendars at an instant. |
| `internal/bbt` | The strip area token. |
| `internal/screen` | The fields `<name>.*` and the strip area in the render. |
| `internal/server` | The values of each show and of each tick. |
| `internal/menu` | The ticks of the strip area. |
| `cmd/velourbbs` | `velourbbs preview` and `velourbbs fields`. |

## 14. Acceptance

- A test compares the sun times of section 6 with the files `data/sun/2025.json` to `data/sun/2038.json`
  of the reference: each time differs by at most 20 s.
- A test compares the date phrases of each date from 2025-01-01 to 2038-12-31 with `text`, `full_text` and `short`
  of `data/ru/<year>.json` of the reference. They are equal.
- A test compares the time of day with the examples of [LT], section 4, and with `scripts/ladoga_time.py`
  for instants at a sunrise, a sunset, 1 ms before them, 00:00 and each relative step.
  The test uses the sun times of the reference data.
- A test covers each error of sections 3, 4 and 10.1, and an instant with a date outside the range.
- A test covers the language choice of section 5 and a place with a zone with summer time.
- A test compares the rows of the strip of section 1 with the sun times of the reference data.
- A test covers the strip at an instant equal to a sunrise, and the sun row without the sunset text
  and without the time of the next sunrise.
- Golden cell dumps of `velourbbs preview` show each field of section 9 and a strip area at A = 24, 72 and 120,
  in a winter day and in a summer day, with the mark text after and before the mark.
- A golden output of `velourbbs preview --keys` shows a live pora and a strip area over a pora change.

## 15. Not in this specification

- The moon.
- The precomputed data of the calendar: `data/`.
- The observed events of the calendar: `observed_events`.
- A place with a polar day or a polar night.
- Other calendar formats.
