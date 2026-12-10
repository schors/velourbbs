package calendar

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

// loadDefs gives the definitions file of the reference.
func loadDefs(t *testing.T) *Defs {
	t.Helper()
	b, err := os.ReadFile("testdata/ladoga-definitions.json")
	if err != nil {
		t.Fatal(err)
	}
	d, errs := Parse(b)
	if errs != nil {
		t.Fatalf("Parse: %v", errs)
	}
	return d
}

// TestDateReference compares the date phrases of each date from 2025 to 2038 with the data
// of the reference (section 14).
func TestDateReference(t *testing.T) {
	d := loadDefs(t)
	count := 0
	for year := 2025; year <= 2038; year++ {
		b, err := os.ReadFile(fmt.Sprintf("testdata/ru/%d.json", year))
		if err != nil {
			t.Fatal(err)
		}
		var f struct {
			Dates map[string]struct {
				Text     string `json:"text"`
				FullText string `json:"full_text"`
				Short    string `json:"short"`
			} `json:"dates"`
		}
		if err := json.Unmarshal(b, &f); err != nil {
			t.Fatal(err)
		}
		for ds, want := range f.Dates {
			c, err := time.Parse(time.DateOnly, ds)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.texts(dayNumber(c.Year(), c.Month(), c.Day()), c.Year())
			if err != nil {
				t.Fatalf("%s: %v", ds, err)
			}
			if got.text != want.Text || got.fullText != want.FullText || got.short != want.Short {
				t.Errorf("%s: %q, %q, %q; want %q, %q, %q", ds, got.text, got.fullText, got.short,
					want.Text, want.FullText, want.Short)
			}
			count++
		}
	}
	if count != 5113 {
		t.Errorf("%d dates, want 5113", count)
	}
}

func TestDayNumber(t *testing.T) {
	for _, c := range []time.Time{
		time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2000, 2, 29, 0, 0, 0, 0, time.UTC),
		time.Date(2099, 12, 31, 0, 0, 0, 0, time.UTC), time.Date(1999, 3, 1, 0, 0, 0, 0, time.UTC),
	} {
		n := dayNumber(c.Year(), c.Month(), c.Day())
		if want := int(c.Unix() / 86400); n != want {
			t.Errorf("dayNumber(%s) = %d, want %d", c.Format(time.DateOnly), n, want)
		}
		if got := dateOf(n); got != (Date{c.Year(), c.Month(), c.Day()}) {
			t.Errorf("dateOf(%d) = %s", n, got)
		}
	}
}

func TestFill(t *testing.T) {
	for _, tt := range []struct{ tpl, want string }{
		{"{a} and {b}", "x and {a}"},
		{"{ a} {} {a-b} {a", "{ a} {} {a-b} {a"},
		{"{{a}}", "{x}"},
	} {
		if got := fill(tt.tpl, "a", "x", "b", "{a}"); got != tt.want {
			t.Errorf("fill(%q) = %q, want %q", tt.tpl, got, tt.want)
		}
	}
}
