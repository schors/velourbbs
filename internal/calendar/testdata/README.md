# Data of the reference

The files of this directory come from
[ladoga-calendar](https://github.com/schors/ladoga-calendar) at the commit
`d868d667ed5384dbdd50c0f4b51c5a0627e991f6`. Their license is CC0 1.0 Universal.

| File | Source |
|---|---|
| `ladoga-definitions.json` | `ladoga-definitions.json`, copied unchanged. |
| `ru/2025.json` to `ru/2038.json` | `data/ru/<year>.json`, copied unchanged. |
| `sun/` | `data/sun/<year>.json`: see `sun/README.md`. |
| `time.json` | Made with the function `describe` of `scripts/ladoga_time.py` (below). |

`time.json` has one case on each line. A case has an instant, the sun times of the dates
before, of and after the date of the instant in Unix milliseconds, and the texts that
`describe` gives with the names of `time` of `ladoga-definitions.json` and the UTC offset
of Moscow, +03:00:

- the examples of `docs/ladoga-time.md`, section 4, with their round sun times;
- for 2025-12-21, 2026-06-21 and 2031-09-23 with the sun times of `data/sun/`:
  00:00, each sunrise, solar noon and sunset, 1 ms before it, and the instants
  at each step of the relative text around it and 1 ms before the step.

The tests of `docs/specs/calendar.md`, section 14, read these files.
