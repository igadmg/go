# E2E tests for GONE

Здесь лежит проверка, что компилятор действительно принимает GONE-синтаксис,
понижает его в обычный Go и что результат можно проверить глазами и собрать
независимо.

## Раскладка

```
test/gone/
  testdata/mod/              # модуль gone.test/demo
    go.mod                   # require + replace на заглушку runtime
    demo.gone.go             # //go:build gone + GONE-декларации
    plain.go                 # обычный Go в том же пакете
  testdata/runtime/goecs/    # минимальная заглушка github.com/Mishka-Squat/goecs
  golden/                    # эталон: schema + отформатированный lowered-пакет
```

## Соглашение о файлах

- имя: `*.gone.go`;
- шапка: `//go:build gone`;
- в файле должен быть явный `import ecs "github.com/Mishka-Squat/goecs"`
  (см. D12 в `gone/doc/04.decisions.md`).

Стоковый Go без `-tags=gone` эти файлы игнорирует, поэтому не падает на
незнакомом синтаксисе.

## Запуск

```sh
gone/scripts/golden.sh          # проверка
gone/scripts/golden.sh update   # перезаписать golden (с ревью diff)
```

`golden.sh`:

1. собирает `test/gone/testdata/mod` форковым тулчейном с
   `-gone-dump-gen` и `-gone-dump-schema`;
2. форматирует дамп штатным `gofmt` (заодно проверяя, что это валидный Go);
3. сравнивает с `test/gone/golden`;
4. при `STOCK_GO_BIN=/path/to/stock/go` собирает дамп **стоковым** Go.

Полный прогон — `gone/scripts/test.sh`.
