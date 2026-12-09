package menu

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/schors/velourbbs/internal/bbs"
	"github.com/schors/velourbbs/internal/screen"
)

// texts gives a pick of every with n texts.
func texts(every screen.Every, n int) *screen.PickSpec {
	p := &screen.PickSpec{Dir: "daily", Every: every, Rows: 1}
	for i := range n {
		p.Texts = append(p.Texts, screen.PickText{Path: "daily/" + string(rune('a'+i)) + ".md"})
	}
	return p
}

// The periods follow the clock of the time: an hour, a day, a week from Monday (text-pick, section 6).
func TestPeriod(t *testing.T) {
	zone := time.FixedZone("UTC+3", 3*3600)
	at := func(s string) time.Time {
		tm, err := time.ParseInLocation("2006-01-02 15:04", s, zone)
		if err != nil {
			t.Fatal(err)
		}
		return tm
	}
	tests := []struct {
		every screen.Every
		a, b  string
		same  bool
	}{
		{screen.EveryDay, "2026-12-09 00:00", "2026-12-09 23:59", true},
		{screen.EveryDay, "2026-12-09 23:59", "2026-12-10 00:00", false},
		{screen.EveryHour, "2026-12-09 10:00", "2026-12-09 10:59", true},
		{screen.EveryHour, "2026-12-09 10:59", "2026-12-09 11:00", false},
		// 2026-12-07 is a Monday.
		{screen.EveryWeek, "2026-12-07 00:00", "2026-12-13 23:59", true},
		{screen.EveryWeek, "2026-12-06 23:59", "2026-12-07 00:00", false},
		{screen.EveryWeek, "1969-12-29 00:00", "1970-01-04 23:59", true},
	}
	for _, tt := range tests {
		if got := period(tt.every, at(tt.a)) == period(tt.every, at(tt.b)); got != tt.same {
			t.Errorf("every %d: %s and %s: same %v, want %v", tt.every, tt.a, tt.b, got, tt.same)
		}
	}
	// The local clock gives the day: 00:30 at UTC+3 is the day before in UTC.
	tm := at("2026-12-10 00:30")
	if period(screen.EveryDay, tm) == period(screen.EveryDay, tm.UTC()) {
		t.Error("the day does not follow the zone of the time")
	}
}

// Each cycle shows each text once, and no text shows in two periods in a row.
// The order is the same for the same texts.
func TestPeriodText(t *testing.T) {
	for n := 1; n <= 7; n++ {
		p := texts(screen.EveryDay, n)
		seed := pickSeed(p)
		prev := -1
		for c := int64(-3); c < 40; c++ {
			seen := map[int]bool{}
			for i := range int64(n) {
				k := periodText(n, c*int64(n)+i, seed)
				if k < 0 || k >= n || seen[k] {
					t.Fatalf("n %d, cycle %d: text %d again or out of range", n, c, k)
				}
				seen[k] = true
				if n > 1 && k == prev {
					t.Fatalf("n %d, cycle %d: text %d in two periods in a row", n, c, k)
				}
				prev = k
			}
		}
	}
	a, b := texts(screen.EveryDay, 5), texts(screen.EveryDay, 5)
	b.Texts[4].Path = "daily/z.md"
	if pickSeed(a) != pickSeed(texts(screen.EveryDay, 5)) || pickSeed(a) == pickSeed(b) {
		t.Error("the seed does not follow the texts")
	}
}

// "show" picks a random text that is not the last text.
func TestChooseShow(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	if got := choose(texts(screen.EveryShow, 1), time.Time{}, rng, 0); got != 0 {
		t.Errorf("one text: %d", got)
	}
	p := texts(screen.EveryShow, 3)
	last := choose(p, time.Time{}, rng, -1)
	seen := map[int]bool{}
	for range 100 {
		k := choose(p, time.Time{}, rng, last)
		if k == last {
			t.Fatalf("text %d two times in a row", k)
		}
		seen[k], last = true, k
	}
	if len(seen) != 3 {
		t.Errorf("texts %v, want all 3", seen)
	}
}

// Two shows in one day give the same text. The next day gives another text.
func TestChooseDay(t *testing.T) {
	p := texts(screen.EveryDay, 4)
	day := time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)
	a := choose(p, day, rand.New(rand.NewPCG(1, 2)), -1)
	b := choose(p, day.Add(10*time.Hour), rand.New(rand.NewPCG(3, 4)), a)
	c := choose(p, day.Add(24*time.Hour), rand.New(rand.NewPCG(1, 2)), -1)
	if a != b || a == c {
		t.Errorf("day texts %d, %d, next day %d", a, b, c)
	}
}

// The hours of a summer time change: each real hour has its own period, and the next hour
// is the next period. With 2 texts, two hours in a row show two texts.
func TestPeriodSummerTime(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	for _, start := range []time.Time{
		time.Date(2026, 3, 29, 0, 30, 0, 0, time.UTC),  // 01:30 CET, then 03:30 CEST
		time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC), // 02:30 CEST, then 02:30 CET
	} {
		a := period(screen.EveryHour, start.In(berlin))
		b := period(screen.EveryHour, start.Add(time.Hour).In(berlin))
		if b != a+1 {
			t.Errorf("%v: periods %d and %d, want two periods in a row", start, a, b)
		}
		if periodText(2, a, 0) == periodText(2, b, 0) {
			t.Errorf("%v: the same text in two hours in a row", start)
		}
	}
	// An offset with 30 minutes: an hour starts at the minute 0 of the clock.
	india := time.FixedZone("IST", 5*3600+1800)
	if period(screen.EveryHour, time.Date(2026, 1, 1, 10, 59, 0, 0, india)) ==
		period(screen.EveryHour, time.Date(2026, 1, 1, 11, 0, 0, 0, india)) {
		t.Error("the hour does not start at the minute 0 of the clock")
	}
}

// After a change of the language, "show" does not repeat the last text of the same screen.
func TestPickLang(t *testing.T) {
	pick := func() *screen.PickSpec {
		p := texts(screen.EveryShow, 2)
		for i := range p.Texts {
			p.Texts[i].Content = &screen.Content{Title: p.Texts[i].Path}
		}
		return p
	}
	en, ru := &screen.Screen{Name: "main", Pick: pick()}, &screen.Screen{Name: "main", Pick: pick()}
	m := &bbs.Model{}
	m.Config.Zone = time.UTC
	ss := &Session{m: m, t: &fakeTerm{}, rng: rand.New(rand.NewPCG(1, 2)), picked: map[string]string{}}
	last := ss.pick(en).Title
	for range 20 {
		s := en
		if last == en.Pick.Texts[0].Path {
			s = ru
		}
		got := ss.pick(s).Title
		if got == last {
			t.Fatalf("text %q again after a change of the language", got)
		}
		last = got
	}
}
