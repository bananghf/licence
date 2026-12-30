package main

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/population"
)

var labels = []string{"Мала", "Середня", "Велика", "Дуже велика"}

func category(v int) string {
	switch {
	case v <= 5000:
		return labels[0]
	case v <= 25000:
		return labels[1]
	case v <= 60000:
		return labels[2]
	default:
		return labels[3]
	}
}

// У кожній парі записано значення і кількість його появ.
func byLoop(values []int) [][2]int {
	var result [][2]int
	for i, v := range values {
		total := 0
		first := true
		for j, other := range values {
			if v == other {
				total++
				if j < i {
					first = false
				}
			}
		}
		if first && total > 1 {
			result = append(result, [2]int{v, total})
		}
	}
	return result
}

func byMap(values []int) [][2]int {
	freq := make(map[int]int)
	for _, v := range values {
		freq[v]++
	}
	var result [][2]int
	for _, v := range values {
		if freq[v] > 1 {
			result = append(result, [2]int{v, freq[v]})
			delete(freq, v)
		}
	}
	return result
}

func report(country string, count int, values []int) error {
	if count < 5 || count > 100 || len(values) != count {
		return fmt.Errorf("отримано %d значень замість %d", len(values), count)
	}
	for i, v := range values {
		if v < 500 || v > 100000 {
			return fmt.Errorf("значення № %d поза діапазоном: %d", i+1, v)
		}
	}
	low, high, sum := values[0], values[0], 0
	bins := make(map[string]int)
	for _, v := range values {
		low = min(low, v)
		high = max(high, v)
		sum += v
		bins[category(v)]++
	}
	pairs := byLoop(values)
	if !slices.Equal(pairs, byMap(values)) {
		return fmt.Errorf("результати пошуку повторів різні")
	}
	fmt.Println("Країна:", country)
	fmt.Println("Ряд (тис. осіб):", values)
	fmt.Println("Кількість:", count)
	fmt.Println("Технічна сума:", sum)
	fmt.Println("Мінімум:", low)
	fmt.Println("Максимум:", high)
	fmt.Printf("Середнє: %.2f\n", float64(sum)/float64(count))
	for _, label := range labels {
		fmt.Printf("%s: %d\n", label, bins[label])
	}
	fmt.Println("Вкладені цикли і map: результати збігаються")
	if len(pairs) == 0 {
		fmt.Println("Повторів немає")
	}
	for _, pair := range pairs {
		fmt.Printf("Повтор: %d × %d\n", pair[0], pair[1])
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
	if err != nil || count < 5 || count > 100 {
		return fmt.Errorf("введіть ціле число від 5 до 100")
	}
	country, err := readLine(in, "Назва країни:")
	if err != nil {
		return err
	}
	if country == "" {
		return fmt.Errorf("назва країни порожня")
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
