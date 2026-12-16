package main

import (
	"slices"
	"testing"
)

func TestFilterIndexes(t *testing.T) {
	entries := []entry{
		{level: 0, source: "api", message: "request served"},
		{level: 1, source: "db", message: "slow query"},
		{level: 2, source: "api", message: "Timeout waiting for DB"},
		{level: 0, source: "cache", message: "hit"},
	}
	cases := []struct {
		name     string
		query    string
		minLevel int
		want     []int
	}{
		{"all", "", -1, []int{0, 1, 2, 3}},
		{"min level", "", 1, []int{1, 2}},
		{"source match ignores case", "API", -1, []int{0, 2}},
		{"message match ignores case", "timeout", -1, []int{2}},
		{"query and level", "api", 2, []int{2}},
		{"no match", "missing", -1, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := filterIndexes(entries, c.query, c.minLevel)
			if !slices.Equal(got, c.want) {
				t.Fatalf("filterIndexes(query=%q, minLevel=%d) = %v, want %v", c.query, c.minLevel, got, c.want)
			}
		})
	}
}
