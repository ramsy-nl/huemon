package main

import (
	"math"
	"testing"
)

func TestRawToLux(t *testing.T) {
	cases := []struct {
		raw  int
		want float64
	}{
		{0, 0},
		{-5, 0},
		{1, 1},
		{10001, 10},
		{20001, 100},
		{40001, 10000},
	}
	for _, c := range cases {
		got := rawToLux(c.raw)
		if math.Abs(got-c.want) > 1e-6 {
			t.Errorf("rawToLux(%d) = %v, want %v", c.raw, got, c.want)
		}
	}
}

func TestContainsFold(t *testing.T) {
	cases := []struct {
		hay, needle string
		want        bool
	}{
		{"Woonkamer", "kamer", true},
		{"Woonkamer", "KAMER", true},
		{"Woonkamer", "WOON", true},
		{"Woonkamer", "slaap", false},
		{"Woonkamer", "", true},
		{"", "x", false},
		{"Bewegingssensor buiten", "BUITEN", true},
	}
	for _, c := range cases {
		if got := containsFold(c.hay, c.needle); got != c.want {
			t.Errorf("containsFold(%q, %q) = %v, want %v", c.hay, c.needle, got, c.want)
		}
	}
}
