// Package calendar holds the calendars of a BBS: the definitions files and their checks,
// the sun times, the date and the time of day, and the values of the fields.
// It has no I/O and takes the instant as a value.
// Specification: docs/specs/calendar.md.
package calendar

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Date is a civil date.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// String gives the date as YYYY-MM-DD.
func (d Date) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
}

// Place is a latitude and a longitude in degrees. North and east are positive.
type Place struct {
	Lat, Lon float64
}

// SunTimes are the sunrise, the solar noon and the sunset of a date (section 6),
// whole seconds in the zone of the computation.
type SunTimes struct {
	Sunrise, Noon, Sunset time.Time
}

const (
	sunAltitude = -50.0 / 60          // h₀ in degrees
	siderealDay = 360.98564736629     // degrees of sidereal time per day
	rate        = siderealDay / 86400 // degrees of hour angle per second
	noonSteps   = 5
	riseSteps   = 8
)

var (
	errNoRise = errors.New("the sun does not rise")
	errNoSet  = errors.New("the sun does not set")
)

// Sun gives the sun times of the date d at the place p in the zone (section 6).
// It gives an error when the sun does not rise or does not set at a step.
func Sun(d Date, p Place, zone *time.Location) (SunTimes, error) {
	noon := float64(time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, zone).Unix())
	for range noonSteps {
		h, _ := hourAngle(noon, p.Lon)
		noon -= h / rate
	}
	sunrise, err := riseSet(noon, p, -1)
	if err != nil {
		return SunTimes{}, fmt.Errorf("%w on %s", err, d)
	}
	sunset, err := riseSet(noon, p, 1)
	if err != nil {
		return SunTimes{}, fmt.Errorf("%w on %s", err, d)
	}
	return SunTimes{
		Sunrise: round(sunrise, zone),
		Noon:    round(noon, zone),
		Sunset:  round(sunset, zone),
	}, nil
}

// riseSet does the Newton steps from the solar noon to the hour angle sign·H₀:
// sign −1 gives the sunrise, +1 the sunset.
func riseSet(noon float64, p Place, sign float64) (float64, error) {
	lat := p.Lat * math.Pi / 180
	sinH := math.Sin(sunAltitude * math.Pi / 180)
	t := noon
	for range riseSteps {
		h, dec := hourAngle(t, p.Lon)
		d := dec * math.Pi / 180
		cosH0 := (sinH - math.Sin(lat)*math.Sin(d)) / (math.Cos(lat) * math.Cos(d))
		switch {
		case cosH0 > 1:
			return 0, errNoRise
		case cosH0 < -1:
			return 0, errNoSet
		}
		t += (sign*math.Acos(cosH0)*180/math.Pi - h) / rate
	}
	return t, nil
}

// hourAngle gives the hour angle of the sun at the Unix time unix (seconds)
// at the longitude lon, in [−180, 180), and the declination of the sun, in degrees.
func hourAngle(unix, lon float64) (h, dec float64) {
	dec, ra, gmst := sunPosition(unix)
	return mod360(gmst+lon-ra+180) - 180, dec
}

// sunPosition gives the declination and the right ascension of the sun and the mean
// sidereal time at Greenwich, in degrees, at the Unix time unix (seconds): Meeus,
// chapter 25, low precision, with UT in place of TT.
func sunPosition(unix float64) (dec, ra, gmst float64) {
	const rad = math.Pi / 180
	jd := unix/86400 + 2440587.5
	t := (jd - 2451545) / 36525
	l0 := mod360(280.46646 + t*(36000.76983+t*0.0003032))
	m := (357.52911 + t*(35999.05029-0.0001537*t)) * rad
	c := (1.914602-t*(0.004817+0.000014*t))*math.Sin(m) +
		(0.019993-0.000101*t)*math.Sin(2*m) + 0.000289*math.Sin(3*m)
	omega := (125.04 - 1934.136*t) * rad
	lam := (l0 + c - 0.00569 - 0.00478*math.Sin(omega)) * rad
	eps := (23.439291 - 0.0130042*t + 0.00256*math.Cos(omega)) * rad
	dec = math.Asin(math.Sin(eps)*math.Sin(lam)) / rad
	ra = math.Atan2(math.Cos(eps)*math.Sin(lam), math.Cos(lam)) / rad
	gmst = mod360(280.46061837 + siderealDay*(jd-2451545))
	return dec, ra, gmst
}

// mod360 gives x modulo 360 in [0, 360). The load computes the sun of each date of the range,
// and math.Mod is slow.
func mod360(x float64) float64 {
	x -= 360 * math.Floor(x/360)
	if x >= 360 { // a rounding of a negative x near a multiple of 360
		x = 0
	}
	return x
}

// round gives the Unix time unix (seconds) as a whole second: ½ second goes to the later second.
func round(unix float64, zone *time.Location) time.Time {
	return time.Unix(int64(math.Floor(unix+0.5)), 0).In(zone)
}

// First and last dates of the range (section 2).
var (
	rangeFirst = Date{2000, time.January, 1}
	rangeLast  = Date{2099, time.December, 31}
)

// CheckPlace checks that the sun rises, culminates and sets in each date of the range
// at the place p in the zone, in this order, in the date (section 3).
// The error names the first date that fails.
func CheckPlace(p Place, zone *time.Location) error {
	first := time.Date(rangeFirst.Year, rangeFirst.Month, rangeFirst.Day, 0, 0, 0, 0, time.UTC)
	for i := 0; ; i++ {
		c := first.AddDate(0, 0, i)
		d := Date{c.Year(), c.Month(), c.Day()}
		if err := checkDate(d, p, zone); err != nil {
			return err
		}
		if d == rangeLast {
			return nil
		}
	}
}

// checkDate checks the sun times of the date d (section 3).
func checkDate(d Date, p Place, zone *time.Location) error {
	s, err := Sun(d, p, zone)
	if err != nil {
		return err
	}
	start := time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, zone)
	end := time.Date(d.Year, d.Month, d.Day+1, 0, 0, 0, 0, zone)
	for _, e := range []struct {
		name string
		t    time.Time
	}{{"sunrise", s.Sunrise}, {"solar noon", s.Noon}, {"sunset", s.Sunset}} {
		if e.t.Before(start) || !e.t.Before(end) {
			return fmt.Errorf("the %s of %s is not in the date", e.name, d)
		}
	}
	if !s.Sunrise.Before(s.Noon) || !s.Noon.Before(s.Sunset) {
		return fmt.Errorf("the sun times of %s are not in order", d)
	}
	return nil
}
