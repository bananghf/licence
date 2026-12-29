// Package report формує самодостатній HTML-звіт із уже обчислених показників.
package report

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io"
	"time"

	"population-analyzer/analyzer"
	"population-analyzer/dataset"
)

//go:embed report.tmpl.html
var templateFS embed.FS

type Row struct {
	Index int
	Value int
}

type Category struct {
	Name  string
	Count int
}

type View struct {
	Title       string
	Variant     int
	VariantName string
	Subject     string
	Origin      string
	Mode        string
	ObtainedAt  string
	GeneratedAt string
	Unit        string
	Count       int
	Sum         int
	Min         int
	Max         int
	Mean        string
	Rows        []Row
	Categories  []Category
	Repeats     []analyzer.Repeat
}

func Build(doc dataset.Document, series analyzer.Series, result analyzer.Report, mode string, generated time.Time) View {
	values := series.Values()
	rows := make([]Row, len(values))
	for i, v := range values {
		rows[i] = Row{Index: i + 1, Value: v}
	}
	cats := make([]Category, 4)
	for i, count := range result.Categories {
		cats[i] = Category{Name: analyzer.Size(i).String(), Count: count}
	}
	return View{
		Title:       "Звіт про населення країни",
		Variant:     dataset.Variant,
		VariantName: dataset.VariantName,
		Subject:     series.Country(),
		Origin:      doc.Origin,
		Mode:        mode,
		ObtainedAt:  doc.ObtainedAt,
		GeneratedAt: generated.Format(time.RFC3339),
		Unit:        dataset.Unit,
		Count:       len(values),
		Sum:         result.Sum,
		Min:         result.Min,
		Max:         result.Max,
		Mean:        fmt.Sprintf("%.2f", result.Mean),
		Rows:        rows,
		Categories:  cats,
		Repeats:     result.Repeats,
	}
}

func Render(w io.Writer, view View) error {
	return render(w, view, templateFS, "report.tmpl.html")
}

func RenderTemplate(w io.Writer, view View, src string) error {
	tmpl, err := template.New("report").Option("missingkey=error").Parse(src)
	if err != nil {
		return err
	}
	return tmpl.Execute(w, view)
}

func render(w io.Writer, view View, fs embed.FS, name string) error {
	tmpl, err := template.New(name).Option("missingkey=error").ParseFS(fs, name)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, view); err != nil {
		return err
	}
	_, err = w.Write(buf.Bytes())
	return err
}

func Bytes(view View) ([]byte, error) {
	var buf bytes.Buffer
	if err := Render(&buf, view); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
