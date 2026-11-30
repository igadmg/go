# E2E tests for GONE

Здесь лежит проверка, что компилятор действительно принимает GONE-синтаксис,
понижает его в обычный Go и что результат можно проверить глазами и собрать
независимо.

## Раскладка

```
test/gone/
  testdata/mod/              # модуль gone.test/demo
    go.mod                   # без внешних зависимостей
    demo.gone.go             # //go:build gone + GONE-декларации (entity/query/world/bits) + lazy
    lazy_test.go             # поведенческие тесты lazy/query/lifecycle/save/bits
    0.gone_schema.json       # версии и MD5 сгенерированных типов (пишет компилятор, коммитится)
    0.gone_meta.json         # entity/query/world metadata для глобальной query-фазы (то же)
    zz_gone_queries.go       # world.XQuery() методы от ecs-querygen.sh (коммитится)
    plain.go                 # обычный Go в том же пакете
    other/                   # подпакет gone.test/demo/other (свои entity/query/world)
  testdata/ecs-demo/         # консольный ECS-пример: entity/query/world
    player/                  # подпакет с Player
    enemy/                   # подпакет с Enemy
  golden/                    # schema + lowered/generated пакет
```

`0.gone_schema.json` и `0.gone_meta.json` компилятор перезаписывает при
каждой сборке пакета (D28); версии в сгенерированных дескрипторах зависят
от закоммиченного манифеста.

## Соглашение о файлах

- имя: `*.gone.go` (парсер разбирает GONE-синтаксис в любом `.go`, но
  комментарии для `lazy` сохраняются только в `*.gone.go`);
- шапка: `//go:build gone`;
- в файлах с `entity`/`query`/`world` должен быть явный `import "ecs"`
  (стандартный пакет из `src/ecs`, см. D12): для мира генерируются
  `New<World>()`, регистрация world ID и `Save`/`Load`; `bits` импорта не
  требует;
- annotation-генератору `lazy` нужен `import "lazy"` (стандартный пакет
  `src/lazy`).

Стоковый Go без `-tags=gone` эти файлы игнорирует, поэтому не падает на
незнакомом синтаксисе.

## Запуск

```sh
gone/scripts/golden.sh          # проверка
gone/scripts/golden.sh update   # перезаписать golden (с ревью diff)
```

`golden.sh` (тестов не запускает):

1. собирает `test/gone/testdata/mod` (`go build`) с `-gone-dump-gen` и
   отдельно с `-gone-dump-schema`;
2. собирает второй раз и сравнивает два дампа байт-в-байт (детерминизм);
3. форматирует дамп штатным `gofmt` (заодно проверяя, что это валидный Go)
   и проверяет, что GONE-деклараций в нём не осталось;
4. сравнивает дамп и схему с `test/gone/golden`;
5. при `STOCK_GO_BIN=/path/to/stock/go` собирает дамп **стоковым** Go.

Тесты модуля (`go test -tags=gone -vet=off ./...` в
`test/gone/testdata/mod`) запускает `gone/scripts/test.sh`.

ECS-пример и бенчмарк:

```sh
gone/scripts/ecs-demo.sh          # печатает кадры примера
gone/scripts/ecs-demo.sh --quiet  # только проверка вывода
gone/scripts/ecs-bench.sh
```

Перегенерировать `zz_gone_queries.go` после изменения сущностей/запросов —
`gone/scripts/ecs-querygen.sh` (в `test.sh` не входит).

Полный прогон — `gone/scripts/test.sh`.
