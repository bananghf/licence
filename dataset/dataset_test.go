package dataset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sample() Document {
	seed := int64(0)
	return New("New Zealand", []int{500, 600, 700, 800, 900}, &seed, time.Date(2026, 12, 30, 1, 0, 0, 0, time.FixedZone("EET", 2*3600)))
}

func TestRoundTripKeepsOrderAndSeedZero(t *testing.T) {
	doc := sample()
	data, err := Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Seed == nil || *got.Seed != 0 {
		t.Fatalf("seed 0 lost: %#v", got.Seed)
	}
	if got.Values[0] != 500 || got.Values[4] != 900 || got.ObtainedAt != doc.ObtainedAt {
		t.Fatalf("changed document: %#v", got)
	}
}

func TestRejectsBadDocuments(t *testing.T) {
	good, _ := Encode(sample())
	cases := []string{
		"",
		"{",
		string(good) + string(good),
		strings.Replace(string(good), `"schemaVersion": 1`, `"schemaVersion": 2`, 1),
		strings.Replace(string(good), `"variant": 9`, `"variant": 8`, 1),
		strings.Replace(string(good), `"subject": "New Zealand"`, `"subject": "New Zealand", "extra": 1`, 1),
		strings.Replace(string(good), `"obtainedAt": "2026-12-30T01:00:00+02:00"`, `"obtainedAt": "yesterday"`, 1),
		strings.Replace(string(good), "500", "499", 1),
	}
	for _, raw := range cases {
		if _, err := Decode([]byte(raw)); err == nil {
			t.Fatalf("accepted bad document: %s", raw)
		}
	}
}

func TestMissingFileAndDirectory(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := Load(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("missing file accepted")
	}
	if _, _, err := Load(dir); err == nil {
		t.Fatal("directory accepted")
	}
}

func TestSizeLimit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.json")
	if err := os.WriteFile(path, make([]byte, MaxBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(path); err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Fatalf("want size error, got %v", err)
	}
}
