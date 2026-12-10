package menu

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/schors/velourbbs/internal/bbt"
	"github.com/schors/velourbbs/internal/calendar"
	"github.com/schors/velourbbs/internal/config"
	"github.com/schors/velourbbs/internal/screen"
)

// clockValues gives the values of a session on f: bbs.time with the clock of f (live-screen, section 4).
func clockValues(f *fakeTerm) Values {
	return func(*Session) screen.SessionValues {
		now := f.Now()
		return screen.SessionValues{Time: now.Format("15:04:05"), Clock: now, Layout: "15:04:05", MaxConns: 64}
	}
}

// liveMain is a main screen with a live clock and an item with ask.
const liveMain = `+++
[[item]]
key = "J"
do = "gosub msg"
args = { n = "{in}" }
ask = "N: "
[[item]]
key = "G"
do = "logoff"
+++
T {bbs.time live}
`

// A live page ticks at each whole second while it waits for a key. A frame comes at least 50 ms
// after the frame before. A More row and the line input of ask have no ticks; after the input,
// the page shows again and ticks (live-screen, sections 4 and 5).
func TestLiveTicks(t *testing.T) {
	tests := []struct {
		name  string
		start time.Duration // the show time after fakeStart
		rows  int
		body  string
		keys  []string
		want  []string
	}{
		{"two ticks", 0, 10, liveMain, []string{"+250ms", "+2s", "G"}, []string{
			"page: T 15:04:05", "wait +250ms", "frame 06.000: T 15:04:06", "frame 07.000: T 15:04:07", "wait +2s",
			"page: Bye",
		}},
		{"50 ms after the show", 980 * time.Millisecond, 10, liveMain, []string{"+100ms"}, []string{
			"page: T 15:04:05", "frame 06.030: T 15:04:06", "wait +100ms",
		}},
		{"more", 0, 2, strings.Replace(liveMain, "T {bbs.time live}", "A {bbs.time live}\nB\nC", 1),
			[]string{"+2s", "x", "+1s"}, []string{
				"page: A 15:04:05", "wait +2s no frame", "page: B", "wait +1s",
			}},
		{"ask", 0, 10, liveMain, []string{"J", "+2s", "ESC", "+1s"}, []string{
			"page: T 15:04:05", "page: N:", "line 1:4 76", "wait +2s no frame", "page: T 15:04:05",
			"frame 08.000: T 15:04:08", "wait +1s",
		}},
	}
	// A page with effects: a frame at the show and at each event (live-screen, section 5).
	// The first events come at the show; then the candle events come each 0.2 s and the twinkle
	// events each 0.3 s. With the ticks, a frame waits 50 ms after the frame before.
	effects := `+++
[[effect]]
do = "candle"
at = [1, 1]
chars = "^"
colors = ["1"]
every = 0.2
spread = 0
[[effect]]
do = "twinkle"
at = [3, 1]
chars = "ab"
every = 0.3
spread = 0
[[item]]
key = "J"
do = "gosub msg"
args = { n = "1" }
[[item]]
key = "G"
do = "logoff"
+++
`
	tests = append(tests, []struct {
		name  string
		start time.Duration
		rows  int
		body  string
		keys  []string
		want  []string
	}{
		{"effects", 0, 10, effects + "X a\n", []string{"+700ms", "G"}, []string{
			"page: X a", "frame 05.000: ^ b", "frame 05.200: ^ b", "frame 05.300: ^ a", "frame 05.400: ^ a",
			"frame 05.600: ^ b", "wait +700ms", "page: Bye",
		}},
		{"effects and ticks", 900 * time.Millisecond, 10, effects + "X a {bbs.time live}\n", []string{"+300ms"}, []string{
			"page: X a 15:04:05", "frame 05.900: ^ b 15:04:05", "frame 06.000: ^ b 15:04:06", "frame 06.100: ^ b 15:04:06",
			"frame 06.200: ^ a 15:04:06", "wait +300ms",
		}},
	}...)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ss := load(t, map[string]string{"main": tc.body, "info": "", "long": "", "msg": "+++\n[[item]]\nkey = \"B\"\ndo = \"back\"\n+++\n{arg.n}\n"})
			ft := &fakeTerm{cols: []int{80}, rows: []int{tc.rows}, keys: tc.keys, now: fakeStart.Add(tc.start)}
			_, err := runSession(ft, config.Config{}, ss, "main", clockValues(ft))
			if err != nil && !errors.Is(err, io.EOF) {
				t.Fatal(err)
			}
			if !slices.Equal(ft.log, tc.want) {
				t.Errorf("log:\n%s\nwant:\n%s", strings.Join(ft.log, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

// A cursor move in a live list screen renders with the values of the show; the slots of its base
// have the values of the last tick. The ticks go on (live-screen, section 4).
func TestLiveListMove(t *testing.T) {
	ss := loadList(t, "{bbs.time live}\n")
	ft := &fakeTerm{cols: []int{80}, keys: []string{"L", "+1s", "DOWN", "+1s"}}
	_, err := runSession(ft, config.Config{Start: "main"}, ss, "main", clockValues(ft))
	want := []string{
		"page: Main", "page: 15:04:05", "frame 06.000: 15:04:06|>a.txt| b.txt", "wait +1s",
		"update: 15:04:06| a.txt|>b.txt", "frame 07.000: 15:04:07| a.txt|>b.txt", "wait +1s",
	}
	if !errors.Is(err, io.EOF) || !slices.Equal(ft.log, want) {
		t.Errorf("err %v, log:\n%s\nwant:\n%s", err, strings.Join(ft.log, "\n"), strings.Join(want, "\n"))
	}
}

// stripValues gives the values of a session on f: the strip of each calendar shows the second of the clock
// of f in its sun row (calendar, section 10).
func stripValues(f *fakeTerm) Values {
	return func(*Session) screen.SessionValues {
		now := f.Now()
		return screen.SessionValues{Strip: func(cal string, _ int) calendar.Strip {
			return calendar.Strip{{{Col: 0, Text: cal + now.Format("05"), Kind: calendar.StripText}}}
		}}
	}
}

// stripSettings is the settings of the load of the tests of the strip area: the calendar day.
var stripSettings = bbt.Settings{Layout: screen.Layout{Width: screen.WidthLimits{Min: 24, Max: 80}}, Calendars: []string{"day"}}

// A page with a strip area and no slot ticks: each tick renders the strip area again (calendar, section 10.4).
func TestLiveStrip(t *testing.T) {
	ss := loadFS(t, fstest.MapFS{"screens/main.bbt": {Data: []byte("+++\n[[item]]\nkey = \"G\"\ndo = \"logoff\"\n+++\nX\n{>day.strip}\n")}},
		stripSettings)
	ft := &fakeTerm{cols: []int{80}, keys: []string{"+2s"}}
	_, err := runSession(ft, config.Config{}, ss, "main", stripValues(ft))
	want := []string{"page: X", "frame 06.000: X|day06||", "frame 07.000: X|day07||", "wait +2s"}
	if !errors.Is(err, io.EOF) || !slices.Equal(ft.log, want) {
		t.Errorf("err %v, log:\n%s\nwant:\n%s", err, strings.Join(ft.log, "\n"), strings.Join(want, "\n"))
	}
}

// A cursor move in a list screen keeps the strip area of the last tick (live-screen, section 4).
func TestLiveListStrip(t *testing.T) {
	ss := loadFS(t, listFS("{>day.strip}\n"), stripSettings)
	ft := &fakeTerm{cols: []int{80}, keys: []string{"L", "+1s", "DOWN", "+1s"}}
	_, err := runSession(ft, config.Config{Start: "main"}, ss, "main", stripValues(ft))
	want := []string{
		"page: Main", "page: day05", "frame 06.000: day06|||>a.txt| b.txt", "wait +1s",
		"update: day06||| a.txt|>b.txt", "frame 07.000: day07||| a.txt|>b.txt", "wait +1s",
	}
	if !errors.Is(err, io.EOF) || !slices.Equal(ft.log, want) {
		t.Errorf("err %v, log:\n%s\nwant:\n%s", err, strings.Join(ft.log, "\n"), strings.Join(want, "\n"))
	}
}

// The next tick is the whole second after now, with the monotonic clock reading of now.
func TestNextSecond(t *testing.T) {
	for _, d := range []time.Duration{0, time.Nanosecond, 999 * time.Millisecond} {
		if got, want := nextSecond(fakeStart.Add(d)), fakeStart.Add(time.Second); !got.Equal(want) {
			t.Errorf("nextSecond(+%v) = %v, want %v", d, got, want)
		}
	}
	if got := nextSecond(time.Now()).String(); !strings.Contains(got, " m=") {
		t.Errorf("nextSecond(time.Now()) = %s, want a monotonic clock reading", got)
	}
}
