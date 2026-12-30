package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		code int
		text string
	}{
		{"help", []string{"help"}, 0, "варіант 9"},
		{"hint", []string{"--", "analyze", "-h"}, 0, "--count"},
		{"version", []string{"version"}, 0, "1.0.0"},
		{"noCommand", nil, 2, "Очікується"},
		{"unknown", []string{"unknown"}, 2, "Очікується"},
		{"extra", []string{"version", "extra"}, 2, "Очікується"},
		{"missing", []string{"analyze", "--count", "5"}, 2, "необхідні"},
		{"badSeed", []string{"analyze", "--seed", "x"}, 2, "int64"},
		{"double", []string{"analyze", "--count=8", "--count=5"}, 2, "повтор"},
		{"blank", []string{"analyze", "--subject=   ", "--count=5"}, 2, "назва"},
		{"badCount", []string{"analyze", "--subject=A", "--count=4"}, 2, "кількість"},
		{"helpThreshold", []string{"help"}, 0, "--threshold"},
		{"badThreshold", []string{"analyze", "--count=5", "--subject=A", "--threshold=499"}, 2, "поріг"},
		{"textThreshold", []string{"analyze", "--count=5", "--subject=A", "--threshold=abc"}, 2, "цілим"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diag bytes.Buffer
			unused := func(int, string, *int64) ([]int, error) {
				t.Fatal("unexpected generator call")
				return nil, nil
			}
			code := run(tc.args, &out, &diag, unused)
			if code != tc.code || (code == 0 && diag.Len() != 0) ||
				(code != 0 && out.Len() != 0) ||
				!strings.Contains(out.String()+diag.String(), tc.text) {
				t.Fatalf("want %d %q, got %d %q %q", tc.code, tc.text, code, out.String(), diag.String())
			}
		})
	}
}

func TestSourceErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values []int
		err    error
		want   string
	}{
		{"failed", nil, errors.New("джерело недоступне"), "джерело недоступне"},
		{"short", []int{500, 600, 700, 800}, nil, "отримано 4"},
		{"invalid", []int{500, 600, 700, 800, 499}, nil, "поза межами"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diag bytes.Buffer
			load := func(int, string, *int64) ([]int, error) { return tc.values, tc.err }
			args := []string{"analyze", "--count=5", "--subject=Ukraine"}
			code := run(args, &out, &diag, load)
			if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), tc.want) {
				t.Fatalf("want 1, empty stdout, %q; got %d %q %q", tc.want, code, out.String(), diag.String())
			}
			t.Logf("code=%d stdout=%q stderr=%q", code, out.String(), diag.String())
		})
	}
}

func TestSeedPresence(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		args := []string{"--", "analyze", "--count", "5", "--subject", " New Zealand "}
		if explicit {
			args = append(args, "--seed", "0")
		}
		load := func(n int, country string, seed *int64) ([]int, error) {
			if n != 5 || country != "New Zealand" || (seed != nil) != explicit || (seed != nil && *seed != 0) {
				t.Fatalf("want 5, New Zealand, seed present=%t; got %d %q %v", explicit, n, country, seed)
			}
			return []int{500, 501, 502, 503, 504}, nil
		}
		var out, diag bytes.Buffer
		code := run(args, &out, &diag, load)
		if code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), "Середнє: 502.00") ||
			!strings.Contains(out.String(), "Повторів немає") {
			t.Fatalf("want 0, mean 502.00, no repeats; got %d %q %q", code, out.String(), diag.String())
		}
	}
}

func TestFixedSeed(t *testing.T) {
	var out, diag bytes.Buffer
	args := []string{"analyze", "--count=8", "--subject=Ukraine", "--seed=42"}
	code := run(args, &out, &diag, generate)
	want := "Ряд (тис. осіб): [18000 39400 69900 91500 42000 76000 3500 42000]"
	if code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), want) ||
		!strings.Contains(out.String(), "Середнє: 47787.50") {
		t.Fatalf("want 0 and %q, mean 47787.50; got %d %q %q", want, code, out.String(), diag.String())
	}
	if strings.Contains(out.String(), "не менше") {
		t.Fatalf("threshold line printed without --threshold: %q", out.String())
	}
}

func TestThreshold(t *testing.T) {
	var out, diag bytes.Buffer
	args := []string{"analyze", "--count=8", "--subject=Ukraine", "--seed=42", "--threshold=42000"}
	code := run(args, &out, &diag, generate)
	// 39400 < 42000; 69900, 91500, 42000, 76000, 42000 are not below the threshold.
	want := "Років із населенням не менше 42000 тис. осіб: 5"
	if code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), want) {
		t.Fatalf("want 0 and %q; got %d %q %q", want, code, out.String(), diag.String())
	}
}
