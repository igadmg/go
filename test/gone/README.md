# E2E tests for GONE

Здесь лежит проверка, что компилятор действительно принимает GONE-синтаксис,
понижает его в обычный Go и что результат можно проверить глазами и собрать
независимо. Что проверяет каждая часть `gone/scripts/test.sh` —
[`05.verification.md`](../../gone/doc/05.verification.md).

## Раскладка

```
test/gone/
  testdata/mod/              # модуль gone.test/demo: язык и ECS без внешних зависимостей
    demo.gone, enum.gone, …  # GONE-декларации; тесты по темам — *_test.go
    plain.go                 # обычный Go в том же пакете
    <подпакеты>/             # то, что проверяется между пакетами: импорт, наследование,
                             # события, операторы, bits, enum, позиции //line
    0.gone_schema.json       # версии и MD5 сгенерированных типов (пишет компилятор, коммитится)
    0.gone_meta.json         # entity/query/world metadata для глобальной query-фазы (то же)
    zz_gone_queries.go       # world.XQuery() методы от ecs-querygen.sh (коммитится)
  testdata/ecs-demo/         # консольный ECS-пример: entity/query/world, подпакеты player и enemy
  golden/                    # schema + lowered/generated пакет модуля testdata/mod
  extdemo/                   # внешние генераторы gog и net end-to-end
  gogtest/                   # конформанс gog
  goginput/                  # gog:"input" с заглушками пакетов ввода и raylib
  gogen-diff/                # сравнение аксессоров с записанным выводом gogen-ecs
  install/                   # проверка скриптов установки
```

`0.gone_schema.json` и `0.gone_meta.json` компилятор перезаписывает при
каждой сборке пакета (D28); версии в сгенерированных дескрипторах зависят
от закоммиченного манифеста.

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
