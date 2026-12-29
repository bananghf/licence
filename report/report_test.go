package report

import (
	"strings"
	"testing"
	"time"

	"population-analyzer/analyzer"
	"population-analyzer/dataset"
)

func viewFor(subject string, values []int) View {
	series, err := analyzer.NewSeries(subject, len(values), values)
	if err != nil {
		panic(err)
	}
	result, err := series.Analyze()
	if err != nil {
		panic(err)
	}
	doc := dataset.New(subject, values, nil, time.Date(2026, 12, 30, 1, 0, 0, 0, time.UTC))
	return Build(doc, series, result, "offline", time.Date(2026, 12, 30, 2, 0, 0, 0, time.UTC))
}

func TestRenderContainsFactsAndEscapesText(t *testing.T) {
	view := viewFor(`<b>Тест</b> & "дані"`, []int{500, 600, 700, 800, 900})
	var b strings.Builder
	if err := Render(&b, view); err != nil {
		t.Fatal(err)
	}
	html := b.String()
	for _, want := range []string{"lang=\"uk\"", "Мала", "Середня", "Велика", "Дуже велика", "Повторів немає", "500", "900"} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(html, "<b>Тест</b>") || !strings.Contains(html, "&lt;b&gt;Тест&lt;/b&gt;") {
		t.Fatalf("subject was not escaped: %s", html)
	}
}

func TestScriptTextDoesNotBecomeMarkup(t *testing.T) {
	payload := `<script>document.title='НЕБЕЗПЕЧНО'</script>`
	view := viewFor(payload, []int{1200, 1300, 1400, 1500, 1600})
	var b strings.Builder
	if err := Render(&b, view); err != nil {
		t.Fatal(err)
	}
	html := b.String()
	if strings.Contains(html, payload) || strings.Contains(html, "<script>") {
		t.Fatalf("script text became markup")
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Fatalf("escaped script text missing")
	}
}

func TestBrokenTemplateFails(t *testing.T) {
	view := viewFor("Ukraine", []int{500, 600, 700, 800, 900})
	var b strings.Builder
	if err := RenderTemplate(&b, view, "{{.NoSuchField}}"); err == nil {
		t.Fatal("unknown field accepted")
	}
	if err := RenderTemplate(&b, view, "{{"); err == nil {
		t.Fatal("broken template accepted")
	}
}
