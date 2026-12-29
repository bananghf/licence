// Package analyzer перевіряє та аналізує річні значення в тисячах осіб.
package analyzer

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Size int

const (
	Small Size = iota
	Medium
	Large
	VeryLarge
)

func (s Size) String() string {
	switch s {
	case Small:
		return "Мала"
	case Medium:
		return "Середня"
	case Large:
		return "Велика"
	case VeryLarge:
		return "Дуже велика"
	default:
		return "Невідома"
	}
}

type Series struct {
	country string
	values  []int
}

type Repeat struct {
	Value, Times int
}

type Report struct {
	Sum, Min, Max int
	Mean          float64
	Categories    [4]int
	Repeats       []Repeat
}

func Validate(count int, country string) error {
	if count < 5 || count > 100 {
		return fmt.Errorf("кількість має бути від 5 до 100")
	}
	name := strings.TrimSpace(country)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 100 {
		return fmt.Errorf("назва країни має містити від 1 до 100 символів")
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return fmt.Errorf("назва містить керівний символ")
	}
	return nil
}

func NewSeries(country string, count int, values []int) (Series, error) {
	if err := Validate(count, country); err != nil {
		return Series{}, err
	}
	if len(values) != count {
		return Series{}, fmt.Errorf("отримано %d замість %d", len(values), count)
	}
	for i, v := range values {
		if v < 500 || v > 100000 {
			return Series{}, fmt.Errorf("рік № %d: значення поза межами", i+1)
		}
	}
	return Series{strings.TrimSpace(country), slices.Clone(values)}, nil
}

func (s Series) Country() string { return s.country }
func (s Series) Values() []int   { return slices.Clone(s.values) }

func category(v int) Size {
	switch {
	case v <= 5000:
		return Small
	case v <= 25000:
		return Medium
	case v <= 60000:
		return Large
	default:
		return VeryLarge
	}
}

func (s Series) Analyze() (Report, error) {
	if len(s.values) == 0 {
		return Report{}, fmt.Errorf("порожній ряд")
	}
	r := Report{Min: s.values[0], Max: s.values[0]}
	for _, v := range s.values {
		r.Min = min(r.Min, v)
		r.Max = max(r.Max, v)
		r.Sum += v
		r.Categories[category(v)]++
	}
	r.Mean = float64(r.Sum) / float64(len(s.values))
	r.Repeats = byMap(s.values)
	if !slices.Equal(r.Repeats, byLoop(s.values)) {
		return Report{}, fmt.Errorf("результати пошуку повторів різні")
	}
	return r, nil
}
