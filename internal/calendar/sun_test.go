package calendar

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

func loadZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// sunFile is the part of a file data/sun/<year>.json of the reference that the test reads.
type sunFile struct {
	Location struct {
		Lat float64 `json:"latitude_deg"`
		Lon float64 `json:"longitude_deg"`
	} `json:"reference_location"`
	Timezone string                       `json:"timezone"`
	Dates    map[string]map[string]string `json:"dates"`
}

// TestSunReference compares the sun times with the data of the reference (section 14).
func TestSunReference(t *testing.T) {
	const tolerance = 20 * time.Second
	var worst time.Duration
	for year := 2025; year <= 2038; year++ {
		b, err := os.ReadFile(fmt.Sprintf("testdata/sun/%d.json", year))
		if err != nil {
			t.Fatal(err)
		}
		var f sunFile
		if err := json.Unmarshal(b, &f); err != nil {
			t.Fatal(err)
		}
		zone := loadZone(t, f.Timezone)
		p := Place{f.Location.Lat, f.Location.Lon}
		if len(f.Dates) < 365 {
			t.Fatalf("%d: %d dates", year, len(f.Dates))
		}
		for ds, events := range f.Dates {
			c, err := time.Parse(time.DateOnly, ds)
			if err != nil {
				t.Fatal(err)
			}
			s, err := Sun(Date{c.Year(), c.Month(), c.Day()}, p, zone)
			if err != nil {
				t.Fatalf("%s: %v", ds, err)
			}
			for name, got := range map[string]time.Time{"sunrise": s.Sunrise, "solar_noon": s.Noon, "sunset": s.Sunset} {
				want, err := time.Parse(time.RFC3339, events[name])
				if err != nil {
					t.Fatalf("%s %s: %v", ds, name, err)
				}
				diff := got.Sub(want).Abs()
				worst = max(worst, diff)
				if diff > tolerance {
					t.Errorf("%s %s: %s, want %s ± %s", ds, name, got.UTC().Format(time.RFC3339), events[name], tolerance)
				}
			}
		}
	}
	t.Logf("the largest difference: %s", worst)
}

func TestSunExample(t *testing.T) {
	// Section 10.2: the solar day of 24 November 2026 at the reference place.
	moscow := loadZone(t, "Europe/Moscow")
	p := Place{59.95, 31.04}
	s, err := Sun(Date{2026, time.November, 24}, p, moscow)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name      string
		got, want time.Time
	}{
		{"sunrise", s.Sunrise, time.Date(2026, time.November, 24, 9, 14, 54, 0, moscow)},
		{"sunset", s.Sunset, time.Date(2026, time.November, 24, 16, 9, 29, 0, moscow)},
	} {
		if d := c.got.Sub(c.want).Abs(); d > 20*time.Second {
			t.Errorf("%s: %s, want %s", c.name, c.got, c.want)
		}
		if c.got.Location() != moscow || c.got.Nanosecond() != 0 {
			t.Errorf("%s: %s is not a whole second in the zone", c.name, c.got)
		}
	}
	if !s.Sunrise.Before(s.Noon) || !s.Noon.Before(s.Sunset) {
		t.Errorf("not in order: %+v", s)
	}
}

func TestSunSummerTime(t *testing.T) {
	// The summer time changes the start of the search, not the sun times.
	berlin := loadZone(t, "Europe/Berlin")
	p := Place{52.52, 13.40}
	for _, d := range []Date{
		{2026, time.March, 28}, {2026, time.March, 29}, {2026, time.March, 30},
		{2026, time.October, 24}, {2026, time.October, 25}, {2026, time.October, 26},
		{2026, time.June, 21}, {2026, time.December, 21},
	} {
		local, err := Sun(d, p, berlin)
		if err != nil {
			t.Fatal(err)
		}
		utc, err := Sun(d, p, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if !local.Sunrise.Equal(utc.Sunrise) || !local.Noon.Equal(utc.Noon) || !local.Sunset.Equal(utc.Sunset) {
			t.Errorf("%s: %+v in Europe/Berlin, %+v in UTC", d, local, utc)
		}
	}
	// The solar noon moves one hour on the days of the change:
	// about 12:11 and 13:11 in March, about 12:50 and 11:50 in October.
	for _, c := range []struct {
		d    Date
		hour int
	}{{Date{2026, time.March, 28}, 12}, {Date{2026, time.March, 29}, 13}, {Date{2026, time.October, 24}, 12}, {Date{2026, time.October, 25}, 11}} {
		s, err := Sun(c.d, p, berlin)
		if err != nil {
			t.Fatal(err)
		}
		if s.Noon.Hour() != c.hour {
			t.Errorf("%s: the solar noon %s, want the hour %d", c.d, s.Noon, c.hour)
		}
	}
	if err := CheckPlace(p, berlin); err != nil {
		t.Errorf("Europe/Berlin: %v", err)
	}
}

func TestCheckPlace(t *testing.T) {
	moscow := loadZone(t, "Europe/Moscow")
	for _, c := range []struct {
		name string
		p    Place
		zone *time.Location
		want string
	}{
		{"reference", Place{59.95, 31.04}, moscow, ""},
		{"latitude 65", Place{65, 45}, loadZone(t, "Etc/GMT-3"), ""},
		{"latitude -65", Place{-65, -60}, loadZone(t, "Etc/GMT+4"), ""},
		{"latitude 65, sunset after midnight", Place{65, 31.04}, moscow, "the sunset of 2000-05-28 is not in the date"},
		{"polar night", Place{70, 0}, time.UTC, "the sun does not rise on 2000-01-01"},
		{"polar day", Place{-70, 0}, time.UTC, "the sun does not set on 2000-01-01"},
		{"sunrise before midnight", Place{0, 170}, time.UTC, "the sunrise of 2000-01-01 is not in the date"},
		{"sunset after midnight", Place{0, -170}, time.UTC, "the sunset of 2000-01-01 is not in the date"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := CheckPlace(c.p, c.zone)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestCheckDate(t *testing.T) {
	// A polar day that starts in the range: the first date without a sunset.
	if err := checkDate(Date{2000, time.June, 21}, Place{70, 0}, time.UTC); err == nil || err.Error() != "the sun does not set on 2000-06-21" {
		t.Errorf("got %v", err)
	}
	if err := checkDate(Date{2099, time.December, 31}, Place{59.95, 31.04}, time.UTC); err != nil {
		t.Errorf("got %v", err)
	}
}

func TestRound(t *testing.T) {
	for _, c := range []struct {
		unix float64
		want int64
	}{{10.4999, 10}, {10.5, 11}, {10.5001, 11}, {11, 11}} {
		if got := round(c.unix, time.UTC).Unix(); got != c.want {
			t.Errorf("round(%v) = %d, want %d", c.unix, got, c.want)
		}
	}
}

func TestDateString(t *testing.T) {
	if got := (Date{2000, time.January, 1}).String(); got != "2000-01-01" {
		t.Errorf("got %q", got)
	}
}
