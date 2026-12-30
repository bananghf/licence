# population-analyzer

Варіант 9. Населення країни за рік, 500–100000 тис. осіб.

## Запуск

```bash
go test ./...
go run . -- help
go run . -- version
go run . -- analyze --count 8 --subject Ukraine --seed 42
go run . -- analyze --count 8 --subject Ukraine --seed 42 --threshold 42000
go run . -- analyze --count 5 --subject "New Zealand"
```

Для `analyze` обов’язкові `--count` і `--subject`. `--seed` і `--threshold` необов’язкові.
`--threshold` — ціле від 500 до 100000. Якщо його задано, програма додатково виводить кількість років із населенням не менше за поріг.

Код завершення: `0` — успіх, `1` — помилка даних або генерації, `2` — помилка аргументів.
Звичайний результат іде в stdout, діагностика — в stderr.
