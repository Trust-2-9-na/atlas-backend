package controllers

import (
	"time"
)

// Nager returns HTTP 204 / empty JSON for Zambia (ZM). We provide a local list aligned with
// common Zambian statutory public holidays (fixed + Western Easter + first Mondays in July/August).
// HR should still verify against current law / proclamations (e.g. Prayer Day, substitute Mondays).

func zambiaEmbeddedPublicHolidays(year int) []nagerPublicHoliday {
	if year < 1990 || year > 2100 {
		return nil
	}
	var out []nagerPublicHoliday
	add := func(t time.Time, name string) {
		out = append(out, nagerPublicHoliday{
			Date:        t.Format(holidayDateLayout),
			LocalName:   name,
			Name:        name,
			CountryCode: "ZM",
		})
	}
	// Statutory-style dates: if holiday falls on Sunday, following Monday is observed (common Zambian rule).
	obs := func(month time.Month, day int, name string) {
		d := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
		if d.Weekday() == time.Sunday {
			d = d.AddDate(0, 0, 1)
		}
		add(d, name)
	}

	obs(time.January, 1, "New Year's Day")
	obs(time.March, 8, "International Women's Day")
	obs(time.March, 12, "Youth Day")

	e := westernEasterSunday(year)
	add(e.AddDate(0, 0, -2), "Good Friday")
	add(e.AddDate(0, 0, 1), "Easter Monday")

	obs(time.April, 28, "Kenneth Kaunda Day")
	obs(time.May, 1, "Labour Day")
	obs(time.May, 25, "Africa Freedom Day")

	h := firstMondayInMonth(year, time.July)
	add(h, "Heroes' Day")
	add(h.AddDate(0, 0, 1), "Unity Day")

	add(firstMondayInMonth(year, time.August), "Farmers' Day")

	// National Day of Prayer — date can vary; many calendars use 18 Oct. HR may edit.
	obs(time.October, 18, "National Day of Prayer")

	obs(time.October, 24, "Independence Day")
	obs(time.December, 25, "Christmas Day")

	return out
}

func firstMondayInMonth(year int, month time.Month) time.Time {
	t := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	for t.Weekday() != time.Monday {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// westernEasterSunday returns the date of Easter Sunday (Gregorian / Western).
func westernEasterSunday(year int) time.Time {
	a := year % 19
	b := year / 100
	c := year % 100
	d := b / 4
	e := b % 4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i := c / 4
	k := c % 4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	n := h + l - 7*m + 114
	month := time.Month(n / 31)
	day := n%31 + 1
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
