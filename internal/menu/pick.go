package menu

import (
	"hash/fnv"
	"math/rand/v2"
	"time"

	"github.com/schors/velourbbs/internal/screen"
)

// choose gives the index of the shown text of the pick p (text-pick, section 6).
// now is the time of the show in the time zone of [screen] zone. rng is the random source
// of "show". last is the index of the last shown text of the pick in the session, or -1.
func choose(p *screen.PickSpec, now time.Time, rng *rand.Rand, last int) int {
	n := len(p.Texts)
	if p.Every == screen.EveryShow {
		if n == 1 || last < 0 {
			return rng.IntN(n)
		}
		i := rng.IntN(n - 1) // each text except the last
		if i >= last {
			i++
		}
		return i
	}
	return periodText(n, period(p.Every, now), pickSeed(p))
}

// period gives the number of the period of every that holds t: the hours, the days or the weeks
// from 1970-01-01 of the clock of t. A week starts on Monday: 1970-01-01 is a Thursday.
// The hours count the real hours: a change of the offset by whole hours, for example a summer time,
// skips no number and gives each hour of the clock its own number.
// The part of the offset under one hour keeps the start of an hour at the minute 0 of the clock.
func period(every screen.Every, t time.Time) int64 {
	if every == screen.EveryHour {
		_, off := t.Zone()
		return floorDiv(t.Unix()+int64(off%3600), 3600)
	}
	y, m, d := t.Date()
	days := floorDiv(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix(), 24*3600)
	switch every {
	case screen.EveryWeek:
		return floorDiv(days+3, 7)
	}
	return days
}

// periodText gives the index of the text of the period p of n texts (text-pick, section 6).
// The periods go in cycles of n periods. Each cycle has its own random order from the seed.
// When the first text of a cycle is the last text of the cycle before, the first two texts
// of the cycle change places. With 2 texts, the order alternates.
func periodText(n int, p int64, seed uint64) int {
	c, i := floorDiv(p, int64(n)), int(p-floorDiv(p, int64(n))*int64(n))
	switch n {
	case 1:
		return 0
	case 2:
		return (i + int(seed%2)) % 2
	}
	order := cycleOrder(n, c, seed)
	// With n > 2, the change of places keeps the last text of the cycle before.
	if order[0] == cycleOrder(n, c-1, seed)[n-1] {
		order[0], order[1] = order[1], order[0]
	}
	return order[i]
}

// cycleOrder gives the random order of the cycle c of n texts.
func cycleOrder(n int, c int64, seed uint64) []int {
	return rand.New(rand.NewPCG(uint64(c), seed)).Perm(n)
}

// pickSeed gives the seed of the order of the pick p: a hash of the directory and the paths
// of the texts. So the order stays after a restart and changes with the texts.
func pickSeed(p *screen.PickSpec) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(p.Dir)) // a hash write has no error
	for _, t := range p.Texts {
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(t.Path))
	}
	return h.Sum64()
}

// floorDiv gives a / b rounded down. b > 0.
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}
