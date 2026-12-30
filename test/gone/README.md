# E2E tests for GONE

Модули, на которых проверяется GONE: компилятор, рантайм `ecs`, драйвер `gone` и
внешние генераторы. Что проверяет каждая часть `gone/scripts/test.sh` —
[`05.verification.md`](../../gone/doc/05.verification.md) §6.

## Раскладка

```
test/gone/
  testdata/mod/              # модуль gone.test/demo: язык и ECS без внешних зависимостей
    demo.gone, enum.gone, …  # GONE-декларации; тесты по темам — *_test.go
    plain.go                 # обычный Go в том же пакете
    <подпакеты>/             # то, что проверяется между пакетами: импорт, наследование,
                             # события, операторы, bits, enum, позиции //line
    0.gone_*.json            # файлы состояния: пишет компилятор, коммитятся
    zz_gone_queries.go       # world.XQuery() методы от ecs-querygen.sh (коммитится)
  testdata/ecs-demo/         # консольный ECS-пример: entity/query/world, подпакеты player и enemy
  golden/                    # schema + lowered/generated пакет модуля testdata/mod
  extdemo/                   # внешние генераторы gog и net end-to-end
  gogtest/                   # конформанс gog
  goginput/                  # gog:"input" с заглушками пакетов ввода и raylib
  gogen-diff/                # сравнение с записанным выводом gogen-ecs; bench-gogen — для
                             # gogen-bench.sh
  install/                   # проверка скриптов установки
```

Файлы состояния — [`02.generator.md`](../../gone/doc/02.generator.md) §10.

## Соглашения

Синтаксис и ключевые слова `.gone` —
[`01.language.md`](../../gone/doc/01.language.md). Тесты пишутся в
`_test.go`: `_test.gone` не поддерживается.

## Запуск

```sh
gone/scripts/golden.sh            # сравнить дамп testdata/mod с golden
gone/scripts/golden.sh update     # перезаписать golden (с ревью diff)
gone/scripts/ecs-demo.sh          # печатает кадры примера
gone/scripts/ecs-demo.sh --quiet  # только проверка вывода
gone/scripts/ecs-bench.sh         # бенчмарк примера
gone/scripts/ecs-querygen.sh      # zz_gone_queries.go после изменения сущностей и запросов
gone/scripts/test.sh              # всё
```
