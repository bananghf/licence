// Package dataset зберігає і читає один навчальний набір населення.
package dataset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"population-analyzer/analyzer"
)

const (
	SchemaVersion = 1
	Variant       = 9
	VariantName   = "Населення країни"
	Unit          = "тис. осіб"
	Origin        = "generator"
	MaxBytes      = 1_048_576
)

// Document — первинний набір. Похідні показники сюди не записуються.
type Document struct {
	SchemaVersion int    `json:"schemaVersion"`
	Variant       int    `json:"variant"`
	VariantName   string `json:"variantName"`
	Subject       string `json:"subject"`
	Unit          string `json:"unit"`
	Origin        string `json:"origin"`
	ObtainedAt    string `json:"obtainedAt"`
	Seed          *int64 `json:"seed"`
	Values        []int  `json:"values"`
}

func New(subject string, values []int, seed *int64, obtained time.Time) Document {
	var seedCopy *int64
	if seed != nil {
		v := *seed
		seedCopy = &v
	}
	return Document{
		SchemaVersion: SchemaVersion,
		Variant:       Variant,
		VariantName:   VariantName,
		Subject:       subject,
		Unit:          Unit,
		Origin:        Origin,
		ObtainedAt:    obtained.Format(time.RFC3339),
		Seed:          seedCopy,
		Values:        append([]int(nil), values...),
	}
}

func Encode(doc Document) ([]byte, error) {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// CategoryYears — частота однієї категорії, включно з нулем.
type CategoryYears struct {
	Name  string `json:"name"`
	Years int    `json:"years"`
}

// Summary — окремий JSON-звіт offline-аналізу.
type Summary struct {
	Country    string          `json:"country"`
	Years      int             `json:"years"`
	Categories []CategoryYears `json:"categories"`
}

func EncodeSummary(country string, years int, result analyzer.Report) ([]byte, error) {
	summary := Summary{
		Country:    country,
		Years:      years,
		Categories: make([]CategoryYears, 0, 4),
	}
	for i, years := range result.Categories {
		summary.Categories = append(summary.Categories, CategoryYears{
			Name:  analyzer.Size(i).String(),
			Years: years,
		})
	}
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func Load(path string) (Document, analyzer.Series, error) {
	f, err := os.Open(path)
	if err != nil {
		return Document{}, analyzer.Series{}, fmt.Errorf("не вдалося відкрити %s: %w", path, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Document{}, analyzer.Series{}, fmt.Errorf("не вдалося прочитати %s: %w", path, err)
	}
	if info.IsDir() {
		return Document{}, analyzer.Series{}, fmt.Errorf("%s є каталогом, а не файлом", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		return Document{}, analyzer.Series{}, fmt.Errorf("читання %s: %w", path, err)
	}
	if len(data) > MaxBytes {
		return Document{}, analyzer.Series{}, fmt.Errorf("%s перевищує межу 1 MiB", path)
	}
	doc, err := Decode(data)
	if err != nil {
		return Document{}, analyzer.Series{}, err
	}
	series, err := analyzer.NewSeries(doc.Subject, len(doc.Values), doc.Values)
	if err != nil {
		return Document{}, analyzer.Series{}, err
	}
	return doc, series, nil
}

func Decode(data []byte) (Document, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return Document{}, fmt.Errorf("порожній JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var doc Document
	if err := dec.Decode(&doc); err != nil {
		return Document{}, fmt.Errorf("некоректний JSON: %w", err)
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		return Document{}, fmt.Errorf("після JSON є другий документ або сторонній текст")
	}
	if err := validate(doc); err != nil {
		return Document{}, err
	}
	return doc, nil
}

func validate(doc Document) error {
	if doc.SchemaVersion != SchemaVersion {
		return fmt.Errorf("непідтримувана версія схеми")
	}
	if doc.Variant != Variant {
		return fmt.Errorf("чужий варіант")
	}
	if doc.VariantName != VariantName {
		return fmt.Errorf("назва варіанта не збігається")
	}
	if doc.Unit != Unit {
		return fmt.Errorf("невідомі одиниці вимірювання")
	}
	if doc.Origin != Origin {
		return fmt.Errorf("невідоме походження набору")
	}
	if _, err := time.Parse(time.RFC3339, doc.ObtainedAt); err != nil {
		return fmt.Errorf("час отримання має бути RFC 3339 з поясом")
	}
	if err := analyzer.Validate(len(doc.Values), doc.Subject); err != nil {
		return err
	}
	for i, v := range doc.Values {
		if v < 500 || v > 100000 {
			return fmt.Errorf("рік № %d: значення поза межами", i+1)
		}
	}
	return nil
}
