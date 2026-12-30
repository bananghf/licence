package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"population-analyzer/analyzer"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/population"
)

func report(country string, count int, values []int) error {
	series, err := analyzer.NewSeries(country, count, values)
	if err != nil {
		return err
	}
	result, err := series.Analyze()
	if err != nil {
		return err
	}
	fmt.Println("Країна:", series.Country())
	fmt.Println("Ряд (тис. осіб):", series.Values())
	fmt.Println("Кількість:", count)
	fmt.Println("Технічна сума:", result.Sum)
	fmt.Println("Мінімум:", result.Min)
	fmt.Println("Максимум:", result.Max)
	fmt.Printf("Середнє: %.2f\n", result.Mean)
	for i, n := range result.Categories {
		fmt.Printf("%s: %d\n", analyzer.Size(i), n)
	}
	if len(result.Repeats) == 0 {
		fmt.Println("Повторів немає")
	}
	for _, pair := range result.Repeats {
		fmt.Printf("Повтор: %d × %d\n", pair.Value, pair.Times)
	}
	return nil
}

func readLine(in *bufio.Scanner, prompt string) (string, error) {
	fmt.Println(prompt)
	if in.Scan() {
		return strings.TrimSpace(in.Text()), nil
	}
	if err := in.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("введення перервано")
}

func run() error {
	fmt.Println("Варіант 9. Населення країни за рік (500–100000 тис. осіб)")
	fmt.Println("Мала: 500–5000; середня: 5001–25000;")
	fmt.Println("велика: 25001–60000; дуже велика: 60001–100000.")
	in := bufio.NewScanner(os.Stdin)
	line, err := readLine(in, "Кількість років (5–100):")
	if err != nil {
		return err
	}
	count, err := strconv.Atoi(line)
	if err != nil {
		return fmt.Errorf("введіть ціле число від 5 до 100")
	}
	country, err := readLine(in, "Назва країни:")
	if err != nil {
		return err
	}
	if err := analyzer.Validate(count, country); err != nil {
		return err
	}
	values, err := population.Generate(count, country)
	if err != nil {
		return fmt.Errorf("генерація: %w", err)
	}
	return report(country, count, values)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Помилка:", err)
		os.Exit(1)
	}
}
