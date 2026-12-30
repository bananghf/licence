package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"population-analyzer/dataset"
)

func fixedNow() time.Time {
	return time.Date(2026, 12, 30, 1, 15, 0, 0, time.FixedZone("EET", 2*3600))
}

func TestCommands(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		code int
		text string
	}{
		{"help", []string{"help"}, 0, "варіант 9"},
		{"hint", []string{"--", "analyze", "-h"}, 0, "--count"},
		{"version", []string{"version"}, 0, "1.1.0"},
		{"noCommand", nil, 2, "Очікується"},
		{"unknown", []string{"unknown"}, 2, "Очікується"},
		{"extra", []string{"version", "extra"}, 2, "Очікується"},
		{"missing", []string{"analyze", "--count", "5"}, 2, "необхідні"},
		{"badSeed", []string{"analyze", "--seed", "x"}, 2, "int64"},
		{"double", []string{"analyze", "--count=8", "--count=5"}, 2, "повтор"},
		{"blank", []string{"analyze", "--subject=   ", "--count=5"}, 2, "назва"},
		{"badCount", []string{"analyze", "--subject=A", "--count=4"}, 2, "кількість"},
		{"badMode", []string{"analyze", "--mode", "cloud", "--count=5", "--subject=A"}, 2, "режим"},
		{"offlineCount", []string{"analyze", "--mode", "offline", "--count", "5"}, 2, "заборонений"},
		{"emptySave", []string{"analyze", "--count=5", "--subject=A", "--save", ""}, 2, "порожній"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diag bytes.Buffer
			unused := func(int, string, *int64) ([]int, error) {
				t.Fatal("unexpected generator call")
				return nil, nil
			}
			code := run(tc.args, &out, &diag, unused, fixedNow)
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
			code := run([]string{"analyze", "--count=5", "--subject=Ukraine"}, &out, &diag, load, fixedNow)
			if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), tc.want) {
				t.Fatalf("want 1, empty stdout, %q; got %d %q %q", tc.want, code, out.String(), diag.String())
			}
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
		code := run(args, &out, &diag, load, fixedNow)
		if code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), "Середнє: 502.00") {
			t.Fatalf("want 0 and mean; got %d %q %q", code, out.String(), diag.String())
		}
	}
}

func TestFixedSeed(t *testing.T) {
	var out, diag bytes.Buffer
	code := run([]string{"analyze", "--count=8", "--subject=Ukraine", "--seed=42"}, &out, &diag, generate, fixedNow)
	want := "Ряд (тис. осіб): [18000 39400 69900 91500 42000 76000 3500 42000]"
	if code != 0 || !strings.Contains(out.String(), want) || !strings.Contains(out.String(), "Середнє: 47787.50") {
		t.Fatalf("got %d %q %q", code, out.String(), diag.String())
	}
}

func TestOnlineSaveAndOfflineReload(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "dataset.json")
	htmlPath := filepath.Join(dir, "report.html")
	var out, diag bytes.Buffer
	code := run([]string{"analyze", "--mode", "online", "--count=8", "--subject=Ukraine", "--seed=42", "--save", jsonPath, "--report", htmlPath}, &out, &diag, generate, fixedNow)
	if code != 0 {
		t.Fatalf("online save failed: %d %s", code, diag.String())
	}
	calls := 0
	load := func(int, string, *int64) ([]int, error) {
		calls++
		return nil, errors.New("generator must stay unused")
	}
	var out2, diag2 bytes.Buffer
	code = run([]string{"analyze", "--mode", "offline", "--input", jsonPath}, &out2, &diag2, load, fixedNow)
	if code != 0 || calls != 0 {
		t.Fatalf("offline failed: %d calls=%d %s", code, calls, diag2.String())
	}
	if !strings.Contains(out2.String(), "Середнє: 47787.50") || !strings.Contains(out2.String(), "[18000 39400 69900 91500 42000 76000 3500 42000]") {
		t.Fatalf("offline analysis changed: %s", out2.String())
	}
	html, err := os.ReadFile(htmlPath)
	if err != nil || !strings.Contains(string(html), "47787.50") || !strings.Contains(string(html), "Ukraine") {
		t.Fatalf("html report mismatch: %v", err)
	}
}

func TestOfflineJSONReport(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "dataset.json")
	summaryPath := filepath.Join(dir, "summary.json")
	values := []int{500, 600, 700, 800, 900}
	doc := dataset.New("Ukraine", values, nil, fixedNow())
	raw, err := dataset.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsonPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	calls := 0
	load := func(int, string, *int64) ([]int, error) {
		calls++
		return nil, errors.New("generator must stay unused")
	}
	var out, diag bytes.Buffer
	code := run([]string{"analyze", "--mode", "offline", "--input", jsonPath, "--json-report", summaryPath}, &out, &diag, load, fixedNow)
	if code != 0 || calls != 0 {
		t.Fatalf("offline json report failed: %d calls=%d %s", code, calls, diag.String())
	}
	got, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	for _, want := range []string{
		`"country": "Ukraine"`,
		`"years": 5`,
		`"name": "Мала"`,
		`"years": 5`,
		`"name": "Середня"`,
		`"name": "Велика"`,
		`"name": "Дуже велика"`,
		`"years": 0`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("summary missing %q: %s", want, text)
		}
	}
}

func TestOfflineJSONReportRejectsOnlineAndBadInput(t *testing.T) {
	dir := t.TempDir()
	summaryPath := filepath.Join(dir, "summary.json")
	var out, diag bytes.Buffer
	code := run([]string{"analyze", "--count=5", "--subject=Ukraine", "--json-report", summaryPath}, &out, &diag, generate, fixedNow)
	if code != 2 || !strings.Contains(diag.String(), "offline") {
		t.Fatalf("online json-report: want 2, got %d %s", code, diag.String())
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	diag.Reset()
	code = run([]string{"analyze", "--mode", "offline", "--input", bad, "--json-report", summaryPath}, &out, &diag, generate, fixedNow)
	if code != 1 {
		t.Fatalf("bad input: want 1, got %d %s", code, diag.String())
	}
	if _, err := os.Stat(summaryPath); !os.IsNotExist(err) {
		t.Fatal("json report was written for bad input")
	}
}

func TestOfflineDoesNotCreateOutputOnBadInput(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	reportPath := filepath.Join(dir, "out.html")
	var out, diag bytes.Buffer
	code := run([]string{"analyze", "--mode", "offline", "--input", bad, "--report", reportPath}, &out, &diag, generate, fixedNow)
	if code != 1 {
		t.Fatalf("want 1, got %d %s", code, diag.String())
	}
	if _, err := os.Stat(reportPath); !os.IsNotExist(err) {
		t.Fatal("html was written for bad input")
	}
}

func TestRefuseOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dataset.json")
	if err := os.WriteFile(path, []byte("keep-me"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	code := run([]string{"analyze", "--count=5", "--subject=Ukraine", "--seed=1", "--save", path}, &out, &diag, generate, fixedNow)
	if code != 1 {
		t.Fatalf("want 1, got %d", code)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "keep-me" {
		t.Fatalf("existing file changed: %q", got)
	}
}

func TestMissingParentAndPartialPair(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "dataset.json")
	missing := filepath.Join(dir, "no-such-dir", "report.html")
	var out, diag bytes.Buffer
	code := run([]string{"analyze", "--count=5", "--subject=Ukraine", "--seed=1", "--save", jsonPath, "--report", missing}, &out, &diag, generate, fixedNow)
	if code != 1 || !strings.Contains(diag.String(), "JSON уже створено") {
		t.Fatalf("want partial failure, got %d %s", code, diag.String())
	}
	if _, err := os.Stat(jsonPath); err != nil {
		t.Fatal("json should remain after html failure")
	}
}

func TestCountBounds(t *testing.T) {
	load := func(n int, country string, seed *int64) ([]int, error) {
		values := make([]int, n)
		for i := range values {
			values[i] = 1000 + i
		}
		return values, nil
	}
	for _, n := range []string{"5", "100"} {
		var out, diag bytes.Buffer
		if code := run([]string{"analyze", "--count=" + n, "--subject=Ukraine"}, &out, &diag, load, fixedNow); code != 0 {
			t.Fatalf("count %s rejected: %s", n, diag.String())
		}
	}
	for _, n := range []string{"4", "101"} {
		var out, diag bytes.Buffer
		if code := run([]string{"analyze", "--count=" + n, "--subject=Ukraine"}, &out, &diag, load, fixedNow); code != 2 {
			t.Fatalf("count %s accepted", n)
		}
	}
}
