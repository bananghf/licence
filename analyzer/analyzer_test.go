package analyzer

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestAnalyze(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values []int
		want   *Report // nil означає, що потрібна помилка
	}{
		{"boundaries", []int{5000, 5001, 25000, 25001, 60000, 60001},
			&Report{180003, 5000, 60001, 30000.5, [4]int{1, 2, 2, 1}, nil}},
		{"firstAppearance", []int{76000, 500, 42000, 76000, 42000},
			&Report{236500, 500, 76000, 47300, [4]int{1, 0, 2, 2}, []Repeat{{76000, 2}, {42000, 2}}}},
		{"firstNotSecond", []int{76000, 42000, 42000, 500, 76000},
			&Report{236500, 500, 76000, 47300, [4]int{1, 0, 2, 2}, []Repeat{{76000, 2}, {42000, 2}}}},
		{"identical", []int{500, 500, 500, 500, 500},
			&Report{2500, 500, 500, 500, [4]int{5, 0, 0, 0}, []Repeat{{500, 5}}}},
		{"three", []int{3500, 5000, 3500, 18000, 3500},
			&Report{33500, 3500, 18000, 6700, [4]int{4, 1, 0, 0}, []Repeat{{3500, 3}}}},
		{"range", []int{500, 100000, 3500, 18000, 42000},
			&Report{164000, 500, 100000, 32800, [4]int{2, 1, 1, 1}, nil}},
		{"hundred", slices.Repeat([]int{100000}, 100),
			&Report{10000000, 100000, 100000, 100000, [4]int{0, 0, 0, 100}, []Repeat{{100000, 100}}}},
		{"empty", []int{}, nil},
		{"short", []int{500, 501, 502, 503}, nil},
		{"long", slices.Repeat([]int{500}, 101), nil},
		{"below", []int{500, 501, 502, 503, 499}, nil},
		{"above", []int{500, 501, 502, 503, 100001}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := NewSeries("Ukraine", len(tc.values), tc.values)
			if tc.want == nil {
				if err == nil {
					t.Fatalf("want error, got %v", s)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Analyze()
			if err != nil {
				t.Fatal(err)
			}
			w := *tc.want
			if got.Sum != w.Sum || got.Min != w.Min || got.Max != w.Max ||
				math.IsNaN(got.Mean) || math.Abs(got.Mean-w.Mean) > 1e-9 ||
				got.Categories != w.Categories || !slices.Equal(got.Repeats, w.Repeats) {
				t.Errorf("want %+v, got %+v", w, got)
			}
		})
	}
}

func TestIsolation(t *testing.T) {
	values := []int{500, 600, 700, 800, 900}
	s, err := NewSeries("  New Zealand  ", 5, values)
	if err != nil {
		t.Fatal(err)
	}
	values[0] = 0
	s.Values()[1] = 0
	r, err := s.Analyze()
	if err != nil || r.Sum != 3500 || s.Country() != "New Zealand" {
		t.Fatalf("want New Zealand, sum 3500, got %v %v %v", s, r, err)
	}
}

func TestInvalidSeries(t *testing.T) {
	if _, err := (Series{}).Analyze(); err == nil {
		t.Fatal("expected error for zero value")
	}
	values := []int{500, 600, 700, 800, 900}
	for _, country := range []string{"", "   ", strings.Repeat("Я", 101), "A\nB"} {
		if _, err := NewSeries(country, 5, values); err == nil {
			t.Errorf("accepted invalid country %q", country)
		}
	}
	if _, err := NewSeries("Ukraine", 6, values); err == nil {
		t.Fatal("expected length mismatch")
	}
}
