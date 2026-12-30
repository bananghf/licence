// Навчальний аналізатор варіанта 9. Дані синтетичні.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"population-analyzer/analyzer"
	"population-analyzer/dataset"
	"population-analyzer/files"
	"population-analyzer/report"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/population"
)

const help = `population-analyzer — варіант 9. Населення країни
Показник: населення за рік, 500–100000 тис. осіб.
Команди: analyze, help, version

online (типовий режим):
  analyze --count N --subject КРАЇНА [--seed S] [--save PATH] [--report PATH]
  N: 5–100. Назва країни: 1–100 символів.
  --save і --report створюють лише новий файл. Наявний файл не перезаписується.

offline:
  analyze --mode offline [--input PATH] [--report PATH] [--json-report PATH]
  Типовий вхідний файл: dataset.json у поточному каталозі.
  --json-report записує окремий JSON-звіт: країна, кількість років і частоти чотирьох категорій.
  --count, --subject, --seed і --save в offline заборонені.
  Генератор в offline не викликається.

Приклад: analyze --count 8 --subject "New Zealand" --seed 42 --save dataset.json`

type source func(int, string, *int64) ([]int, error)

func generate(n int, country string, seed *int64) ([]int, error) {
	if seed == nil {
		return population.Generate(n, country)
	}
	return population.GenerateWithSeed(n, country, *seed)
}

type options struct {
	mode       string
	count      int
	country    string
	seed       *int64
	save       string
	input      string
	report     string
	jsonReport string
	seen       map[string]bool
}

func parse(args []string) (options, error) {
	opt := options{mode: "online", input: "dataset.json", seen: map[string]bool{}}
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mark := func(key, value string) error {
		if opt.seen[key] {
			return fmt.Errorf("повтор прапорця --%s", key)
		}
		opt.seen[key] = true
		switch key {
		case "mode":
			opt.mode = value
		case "count":
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("кількість не є цілим числом")
			}
			opt.count = n
		case "subject":
			opt.country = strings.TrimSpace(value)
		case "seed":
			s, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return fmt.Errorf("потрібне ціле число int64")
			}
			opt.seed = &s
		case "save":
			opt.save = value
		case "input":
			opt.input = value
		case "report":
			opt.report = value
		case "json-report":
			opt.jsonReport = value
		}
		return nil
	}
	for _, key := range []string{"mode", "count", "subject", "seed", "save", "input", "report", "json-report"} {
		key := key
		fs.Func(key, key, func(value string) error { return mark(key, value) })
	}
	for i, arg := range args {
		if arg == "--" {
			return opt, fmt.Errorf("зайвий роздільник --")
		}
		if (arg == "--subject" || arg == "-subject") && i+1 < len(args) && strings.HasPrefix(args[i+1], "-") {
			return opt, fmt.Errorf("для назви з дефісом вкажіть --subject=-Назва")
		}
	}
	if err := fs.Parse(args); err != nil {
		return opt, err
	}
	if fs.NArg() != 0 {
		return opt, fmt.Errorf("зайві аргументи")
	}
	if opt.mode != "online" && opt.mode != "offline" {
		return opt, fmt.Errorf("невідомий режим")
	}
	for _, key := range []string{"save", "input", "report", "json-report"} {
		if opt.seen[key] {
			var path string
			switch key {
			case "save":
				path = opt.save
			case "input":
				path = opt.input
			case "report":
				path = opt.report
			case "json-report":
				path = opt.jsonReport
			}
			if strings.TrimSpace(path) == "" {
				return opt, fmt.Errorf("порожній шлях --%s", key)
			}
		}
	}
	if opt.mode == "online" {
		if opt.seen["input"] {
			return opt, fmt.Errorf("--input заборонений в online")
		}
		if opt.seen["json-report"] {
			return opt, fmt.Errorf("--json-report дозволений лише в offline")
		}
		if !opt.seen["count"] || !opt.seen["subject"] {
			return opt, fmt.Errorf("необхідні --count і --subject")
		}
		if err := analyzer.Validate(opt.count, opt.country); err != nil {
			return opt, err
		}
	} else {
		for _, key := range []string{"count", "subject", "seed", "save"} {
			if opt.seen[key] {
				return opt, fmt.Errorf("--%s заборонений в offline", key)
			}
		}
	}
	if opt.seen["save"] && opt.seen["report"] && samePath(opt.save, opt.report) {
		return opt, fmt.Errorf("--save і --report вказують на один шлях")
	}
	if opt.seen["json-report"] && opt.seen["input"] && samePath(opt.jsonReport, opt.input) {
		return opt, fmt.Errorf("--json-report і --input вказують на один шлях")
	}
	if opt.seen["json-report"] && opt.seen["report"] && samePath(opt.jsonReport, opt.report) {
		return opt, fmt.Errorf("--json-report і --report вказують на один шлях")
	}
	return opt, nil
}

func samePath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

func run(args []string, out, diag io.Writer, load source, now func() time.Time) int {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 1 && args[0] == "version" {
		fmt.Fprintln(out, "population-analyzer 1.1.0")
		return 0
	}
	if (len(args) == 1 && args[0] == "help") ||
		(len(args) == 2 && args[0] == "analyze" && (args[1] == "-h" || args[1] == "--help")) {
		fmt.Fprintln(out, help)
		return 0
	}
	if len(args) == 0 || args[0] != "analyze" {
		fmt.Fprintln(diag, "Очікується analyze, help або version без зайвих аргументів")
		return 2
	}
	opt, err := parse(args[1:])
	if err != nil {
		fmt.Fprintln(diag, "Помилка аргументів:", err)
		return 2
	}

	var doc dataset.Document
	var series analyzer.Series
	if opt.mode == "online" {
		values, err := load(opt.count, opt.country, opt.seed)
		if err != nil {
			fmt.Fprintln(diag, "Помилка генерації:", err)
			return 1
		}
		series, err = analyzer.NewSeries(opt.country, opt.count, values)
		if err != nil {
			fmt.Fprintln(diag, "Помилка даних:", err)
			return 1
		}
		doc = dataset.New(series.Country(), series.Values(), opt.seed, now())
	} else {
		var err error
		doc, series, err = dataset.Load(opt.input)
		if err != nil {
			fmt.Fprintln(diag, "Помилка читання:", err)
			return 1
		}
	}

	result, err := series.Analyze()
	if err != nil {
		fmt.Fprintln(diag, "Помилка аналізу:", err)
		return 1
	}
	printReport(out, series, result)

	var jsonBytes, htmlBytes, summaryBytes []byte
	if opt.seen["save"] {
		jsonBytes, err = dataset.Encode(doc)
		if err != nil {
			fmt.Fprintln(diag, "Помилка JSON:", err)
			return 1
		}
	}
	if opt.seen["report"] {
		view := report.Build(doc, series, result, opt.mode, now())
		htmlBytes, err = report.Bytes(view)
		if err != nil {
			fmt.Fprintln(diag, "Помилка шаблону:", err)
			return 1
		}
	}
	if opt.seen["json-report"] {
		summaryBytes, err = dataset.EncodeSummary(series.Country(), len(series.Values()), result)
		if err != nil {
			fmt.Fprintln(diag, "Помилка JSON-звіту:", err)
			return 1
		}
	}
	if opt.seen["save"] {
		if err := files.WriteNew(opt.save, jsonBytes); err != nil {
			fmt.Fprintln(diag, "Помилка запису:", err)
			return 1
		}
		fmt.Fprintln(out, "Збережено JSON:", opt.save)
	}
	if opt.seen["report"] {
		if err := files.WriteNew(opt.report, htmlBytes); err != nil {
			fmt.Fprintln(diag, "Помилка запису:", err)
			if opt.seen["save"] {
				fmt.Fprintln(diag, "JSON уже створено:", opt.save)
			}
			return 1
		}
		fmt.Fprintln(out, "Збережено HTML:", opt.report)
	}
	if opt.seen["json-report"] {
		if err := files.WriteNew(opt.jsonReport, summaryBytes); err != nil {
			fmt.Fprintln(diag, "Помилка запису:", err)
			return 1
		}
		fmt.Fprintln(out, "Збережено JSON-звіт:", opt.jsonReport)
	}
	return 0
}

func printReport(out io.Writer, s analyzer.Series, r analyzer.Report) {
	values := s.Values()
	fmt.Fprintln(out, "Країна:", s.Country())
	fmt.Fprintln(out, "Ряд (тис. осіб):", values)
	fmt.Fprintln(out, "Кількість:", len(values))
	fmt.Fprintln(out, "Технічна сума:", r.Sum)
	fmt.Fprintln(out, "Мінімум:", r.Min)
	fmt.Fprintln(out, "Максимум:", r.Max)
	fmt.Fprintf(out, "Середнє: %.2f\n", r.Mean)
	for i, count := range r.Categories {
		fmt.Fprintf(out, "%s: %d\n", analyzer.Size(i), count)
	}
	if len(r.Repeats) == 0 {
		fmt.Fprintln(out, "Повторів немає")
	}
	for _, pair := range r.Repeats {
		fmt.Fprintf(out, "Повтор: %d × %d\n", pair.Value, pair.Times)
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, generate, time.Now))
}
