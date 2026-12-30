# population-analyzer

Варіант 9. Населення країни за рік, 500–100000 тис. осіб.

## Запуск

```bash
go test ./...
go run . -- help
go run . -- version
go run . -- analyze --count 8 --subject Ukraine --seed 42
go run . -- analyze --count 5 --subject "New Zealand"
```

Для `analyze` обов’язкові `--count` і `--subject`. `--seed` необов’язковий.

Код завершення: `0` — успіх, `1` — помилка даних або генерації, `2` — помилка аргументів.
Звичайний результат іде в stdout, діагностика — в stderr.
