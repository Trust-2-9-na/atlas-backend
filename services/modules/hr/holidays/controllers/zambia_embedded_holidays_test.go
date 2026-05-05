package controllers

import (
	"testing"
	"time"
)

func TestWesternEasterSunday(t *testing.T) {
	cases := map[int]struct{ m time.Month; d int }{
		2024: {time.March, 31},
		2025: {time.April, 20},
		2026: {time.April, 5},
		2027: {time.March, 28},
	}
	for y, want := range cases {
		got := westernEasterSunday(y)
		if got.Month() != want.m || got.Day() != want.d {
			t.Fatalf("year %d: want %s-%d got %s", y, want.m, want.d, got.Format("2006-01-02"))
		}
	}
}

func TestZambiaEmbedded2026HeroesUnity(t *testing.T) {
	h := firstMondayInMonth(2026, time.July)
	if h.Month() != time.July || h.Day() != 6 || h.Weekday() != time.Monday {
		t.Fatalf("Heroes 2026: got %s", h.Format("2006-01-02 Mon"))
	}
	u := h.AddDate(0, 0, 1)
	if u.Day() != 7 {
		t.Fatalf("Unity 2026: got %s", u.Format("2006-01-02"))
	}
}
