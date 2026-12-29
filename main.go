// Навчальний приклад з використанням ШІ. Дані синтетичні.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"population-analyzer/analyzer"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/population"
)

const help = `population-analyzer — варіант 9. Населення країни
Показник: населення за рік, 500–100000 тис. осіб.
Команди: analyze, help, version
analyze --count N --subject КРАЇНА [--seed S]
N: 5–100. Назва країни: 1–100 символів.
Приклад: analyze --count 8 --subject "New Zealand" --seed 42`

type source func(int, string, *int64) ([]int, error)

func generate(n int, country string, seed *int64) ([]int, error) {
	if seed == nil {
		return population.Generate(n, country)
	}
	return population.GenerateWithSeed(n, country, *seed)
}

type options struct {
	count   int
	country string
	seed    *int64
}

func parse(args []string) (options, error) {
	var opt options
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	seen := make(map[string]bool)
	for _, key := range []string{"count", "subject", "seed"} {
		fs.Func(key, key, func(value string) error {
			if seen[key] {
				return fmt.Errorf("повтор прапорця --%s", key)
			}
			seen[key] = true
			switch key {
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
			}
			return nil
		})
	}
	for i, arg := range args {
		if arg == "--" {
			return opt, fmt.Errorf("зайвий роздільник --")
		}
		if (arg == "--subject" || arg == "-subject") && i+1 < len(args) &&
			strings.HasPrefix(args[i+1], "-") {
			return opt, fmt.Errorf("для назви з дефісом вкажіть --subject=-Назва")
		}
	}
	if err := fs.Parse(args); err != nil {
		return opt, err
	}
	if fs.NArg() != 0 {
		return opt, fmt.Errorf("зайві аргументи")
	}
	if !seen["count"] || !seen["subject"] {
		return opt, fmt.Errorf("необхідні --count і --subject")
	}
	return opt, analyzer.Validate(opt.count, opt.country)
}

func run(args []string, out, diag io.Writer, load source) int {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 1 && args[0] == "version" {
		fmt.Fprintln(out, "population-analyzer 1.0.0")
		return 0
	}
	if (len(args) == 1 && args[0] == "help") ||
		(len(args) == 2 && args[0] == "analyze" &&
			(args[1] == "-h" || args[1] == "--help")) {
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
	values, err := load(opt.count, opt.country, opt.seed)
	if err != nil {
		fmt.Fprintln(diag, "Помилка генерації:", err)
		return 1
	}
	series, err := analyzer.NewSeries(opt.country, opt.count, values)
	if err != nil {
		fmt.Fprintln(diag, "Помилка даних:", err)
		return 1
	}
	report, err := series.Analyze()
	if err != nil {
		fmt.Fprintln(diag, "Помилка аналізу:", err)
		return 1
	}
	printReport(out, series, report)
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
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, generate))
}
