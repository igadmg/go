# E2E tests for GONE

Здесь лежит проверка, что компилятор действительно принимает GONE-синтаксис,
понижает его в обычный Go и что результат можно проверить глазами и собрать
независимо.

## Раскладка

```
test/gone/
  testdata/mod/              # модуль gone.test/demo
    go.mod                   # без внешних зависимостей
    demo.gone.go             # //go:build gone + GONE-декларации + lazy
    lazy_test.go             # поведенческие тесты lazy/query/lifecycle/save
    0.gone_schema.json       # версии и MD5 сгенерированных типов
    0.gone_meta.json         # entity/query/world metadata для глобальной query-фазы
    zz_gone_queries.go       # сгенерированные world.XQuery() методы
    plain.go                 # обычный Go в том же пакете
  testdata/ecs-demo/         # консольный ECS-пример: entity/query/world
    player/                  # подпакет с Player
    enemy/                   # подпакет с Enemy
  golden/                    # schema + lowered/generated пакет
```

## Соглашение о файлах

- имя: `*.gone.go`;
- шапка: `//go:build gone`;
- в файлах с `entity`/`query` должен быть явный `import "ecs"` (стандартный
  пакет из `src/ecs`, см. D12); файлу только с `world` импорт не нужен;
- annotation-генератору `lazy` нужен `import "lazy"` (стандартный пакет
  `src/lazy`).

Стоковый Go без `-tags=gone` эти файлы игнорирует, поэтому не падает на
незнакомом синтаксисе.

## Запуск

```sh
gone/scripts/golden.sh          # проверка
gone/scripts/golden.sh update   # перезаписать golden (с ревью diff)
```

`golden.sh`:

1. собирает и запускает `go test -vet=off` на `test/gone/testdata/mod`;
2. собирает пакет с `-gone-dump-gen` и `-gone-dump-schema`;
3. форматирует дамп штатным `gofmt` (заодно проверяя, что это валидный Go);
4. сравнивает с `test/gone/golden`;
5. при `STOCK_GO_BIN=/path/to/stock/go` собирает дамп **стоковым** Go.

ECS-пример и бенчмарк:

```sh
gone/scripts/ecs-demo.sh          # печатает кадры примера
gone/scripts/ecs-demo.sh --quiet  # только проверка вывода
gone/scripts/ecs-bench.sh
```

Полный прогон — `gone/scripts/test.sh`.
