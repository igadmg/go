# GONE — Go Next Entity

Форк Go, в котором фронтенд компилятора расширяется GONE-конструкциями,
а бэкенд (IR → SSA → линкер → рантайм) остаётся upstream-овым.

Репозиторий — это **весь** тулчейн: `cmd/go`, `cmd/compile`, стандартная
библиотека. Язык GONE живёт в двух местах:

- новые файлы в `src/cmd/compile/internal/gone/` и
  `src/cmd/compile/internal/syntax/gone.go` — фронтенд;
- крошечный набор хуков в upstream-файлах, см. [`hooks.manifest`](hooks.manifest).

Всё, что специфично для GONE, лежит в этом каталоге (`gone/`), чтобы upstream
дерево оставалось максимально чистым и переезд на новый release-branch был
дешёвым.

## Статус

M0–M3 закрыты (ECS-слайсы A–F, миграции, DTO, differential, benchstat);
`gog` и `net` реализованы как внешние генераторы (M3.6), см.
[`doc/14.external-generators.md`](doc/14.external-generators.md). M4
(полный ECS-порт `mengine`) в работе, M5 (тулинг) — частично. Подробно —
[`doc/06.roadmap.md`](doc/06.roadmap.md).
Готовы world/storage (`w.Mover.Make()`, `w.Mover.Enum()`), paged component
storage, refs в компонентах, lifecycle с generation, type IDs/descriptors/`EcsPackage`, флаги полей,
MD5-схема, generation-манифест версий и save/load storage, query-генерация и свободные
системы;
консольный пример проходит полный цикл create → update → query → print.

- [x] M0: структура репозитория, документация, скрипты, скелет `internal/gone`;
- [x] M1: контекстный разбор `type X entity|query|world { ... }`;
- [x] M1: printer печатает GONE-объявления (для `gonefmt`);
- [x] M1: lowering в форму, которую понимает текущий ECS-тулинг;
- [x] M1: `-gone-dump-gen` / `-gone-dump-schema` и golden-тесты;
- [x] M2: `gen/lazy`, вставка деклараций (shallow typecheck/`Oracle`
      удалены в D81);
- [x] `bits`: C-подобные битовые поля (`gen/bits`), `ecs.Id` на них (D31);
- [x] M2: сохранение комментариев и дамп пакета после генерации
      (`-gone-write-gen`; с D81 — `-gone-dump-gen`);
- [x] M3/A: `gen/ecs` entity storage, world и консольный ECS-пример;
- [x] M3/B: stateless query (`Each<Query>` + глобальные `world.XQuery()`);
- [x] M3/D: `world` с полями-хранилищами и свободные системы;
- [x] M3/runtime: `goecs` и его зависимости (`goex/...`, `gamemath/...`,
      `xiter`, `constraints`) перенесены в GOROOT; ECS — пакет `ecs`;
- [x] M3.6: внешние annotation-генераторы: `-gone-materialize`, драйвер
      `gone`, SDK `gone.ext/sdk`, `gone.ext/gog` и `gone.ext/net`,
      e2e `test/gone/extdemo` ([`doc/14.external-generators.md`](doc/14.external-generators.md));
- [x] M3/E: миграции (D57), DTO и debug (D58), differential с `gogen`
      (`gogen-diff.sh`, `test/gone/gogen-diff/full/check.sh`); события —
      D53, id типов для барьеров задач — D54, сохраняемые и временные миры — D34,
      `ecs:"save"` и DTO компонентов — D39;
- [x] M3/F: бенчмарки — `ecs-bench.sh`, `benchstat` с `gogen-ecs` —
      `gogen-bench.sh`; страницы компонентов и `ecs:"rare"` — D41;
- [~] M4: полный ECS-порт — bunnymark и `gone.ext/gog` в `mengine.gone`,
      `input`/`colonization` остались;
- [~] M5: тулинг — `-gone-materialize`, gonepls по манифесту драйвера
      ([`doc/15.editor.md`](doc/15.editor.md)); `gonefmt` для `.gone` нет;
- [x] L2: `.gone` — отдельный язык (D50);
- [x] L1: перегрузка операторов `//gone:operator` для `gamemath` (D33,
      [`doc/10.operators.md`](doc/10.operators.md)) — компилятор и `go/types`
      (`gopls`/`vet` тулчейна GONE), `vector2` размечен;
- [x] I1: наследование сущностей и компонентов, `virtual`/`abstract`, в том числе межпакетное (D35,
      [`doc/11.inheritance.md`](doc/11.inheritance.md)).

Быстрый запуск ECS-примера:

```sh
gone/scripts/rebuild.sh     # после pull: пересобрать тулчейн
gone/scripts/ecs-demo.sh
gone/scripts/ecs-dump.sh    # сгенерированный код примера
gone/scripts/ecs-bench.sh   # 10k entities: update + query
```

Внешние генераторы (gog/net):

```sh
gone/scripts/ext-demo.sh    # materialize + gog/net + gone test
```

Pure-Go поведение не изменилось: `goneProcess` работает только на пакетах,
где есть GONE-декларации или аннотированные генераторы. Подробнее —
[`doc/06.roadmap.md`](doc/06.roadmap.md).

## Установка

```sh
gone/scripts/install.sh            # macOS, Linux: собрать и установить в ~/.local/share/gone
```

```powershell
powershell -ExecutionPolicy Bypass -File gone\scripts\install.ps1   # Windows: в %LOCALAPPDATA%\Programs\Gone
```

Готовые дистрибутивы — архивы и пакеты msi (Windows), pkg (macOS), deb и
rpm (Linux) — собирает `gone/scripts/dist.sh` (`gone/tools/gonedist`):
[`doc/16.install.md`](doc/16.install.md). Ниже — про `install.sh`;
`install.ps1` устроен так же.

Скрипт пересобирает тулчейн (`rebuild.sh`), раскладывает самодостаточный
дистрибутив (`bin/`, `pkg/`, `src/`, `lib/`, `gone/`; файлы, которые
отслеживает git, без игнорируемых) в `--prefix`
(по умолчанию `$HOME/.local/share/gone`) и добавляет в init-файл shell блок
с `GOROOT` и `PATH`. В новом shell команды `go`, `gofmt`, `gone`, `gonefmt`,
`gonepls` идут из установленного GONE; исходное дерево после установки можно
удалить. Root не нужен. Скрипт рассчитан на POSIX sh (macOS, Linux).

На macOS блок также выставляет `GOROOT` через `launchctl`: его видит VS Code,
запущенный из Dock, и находит по нему GONE и gonepls. Отдельная
`GONE_TOOLCHAIN` не нужна. Уже открытый VS Code нужно полностью перезапустить.

Опции: `--prefix DIR`, `--no-build` (взять уже собранное), `--no-gonepls`,
`--no-shell`, `--rc FILE`, `--quiet`. Из распакованного архива скрипт
ничего не собирает и ставит его как есть. Удалить установку вместе с блоком в
init-файле:

```sh
$HOME/.local/share/gone/gone/scripts/uninstall.sh
```

## Сборка и запуск

```sh
cd /path/to/gone/src
./make.bash          # соберёт bin/go и pkg/tool
```

То же самое из любого каталога, с проверкой результата:

```sh
gone/scripts/rebuild.sh          # --quiet прячет вывод make.bash при успехе
```

Дальше — окружение для запуска:

```sh
export GOROOT=/path/to/gone
export PATH="$GOROOT/bin:$PATH"

go version           # go1.27.5
go build -o bin/gone cmd/gone   # драйвер внешних генераторов
```

Ничего не устанавливается в систему и не требует root. Для разработки
`mengine` можно держать стоковый Go для IDE и форк — для сборки.

Проверка:

```sh
gone/scripts/test.sh          # unit gone, syntax, noder/gonefmt, std-пакеты GONE,
                              # querygen, go/types+types2, go/build, gonefmt,
                              # export data .gone-пакета, cmd/gone, gone/ext,
                              # gog/net (ext-demo.sh), gog-компоненты
                              # (test/gone/gogtest), golden, testdata/mod,
                              # state-files.sh, ECS-демо, gogen-diff/full
gone/scripts/golden.sh        # только golden (дамп, детерминизм, сравнение)
gone/scripts/golden.sh update # перезаписать golden (с ревью diff)
```

## Раскладка

| Путь | Назначение |
|---|---|
| `gone/doc/` | документация `00`–`17`, см. ниже |
| `gone/scripts/` | установка: `install.sh`, `uninstall.sh`, `install.ps1`, `uninstall.ps1`, `install-gonepls.sh`; дистрибутивы: `dist.sh`; сборка и проверка: `rebuild.sh`, `test.sh`, `golden.sh`, `check-hooks.sh`, `state-files.sh`, `sync-upstream.sh`; ECS: `ecs-demo.sh`, `ecs-dump.sh`, `ecs-bench.sh`, `ecs-querygen.sh`; внешние генераторы: `ext-demo.sh`; сравнение с `gogen` (нужен `mengine`): `gogen-diff.sh`, `gogen-bench.sh` |
| `gone/tools/querygen/` | глобальная query-фаза (`zz_gone_queries.go`); её запускает драйвер `gone` и `ecs-querygen.sh` |
| `gone/tools/gonedist/` | сборка дистрибутивов: кросс-сборка, архивы, msi/pkg/deb/rpm ([`doc/16.install.md`](doc/16.install.md)) |
| `gone/ext/` | внешний модуль `gone.ext`: SDK, `gog`, `net`, `cmd/{gog,net}-gen` |
| `gone/patches/` | снимки `git format-patch` коммитов `gone` (`sync-upstream.sh --snapshot`) |
| `gone/hooks.manifest` | список всех правок upstream-файлов |
| `gone/upstream.lock` | базовая ветка/коммит/версия upstream |
| `gone/THIRD_PARTY.md` | сторонний код, перенесённый в `GOROOT/src` |
| `src/cmd/compile/internal/gone/` | фронтенд: реестр спеков, lowering, эмиссия, дампы, материализация |
| `src/cmd/compile/internal/gone/gen/` | встроенные генераторы: `bits`, `ecs`, `lazy`, `operator` |
| `src/cmd/compile/internal/syntax/gone*.go` | `GoneKind`, разбор/печать GONE-деклараций, директивы `//gone:`, AST-конструкторы |
| `src/cmd/compile/internal/noder/gone.hook.go` | проводка прохода в конвейер компилятора, регистрация генераторов |
| `src/cmd/compile/gonefmt/` | CLI: форматирует обычный Go; GONE-файлы пока отклоняет, lowering нет |
| `src/cmd/gone/` | драйвер внешних генераторов: `generate`, `build`, `test`, `run`, `clean`, `list`, `overlay` |
| `test/gone/` | e2e: `testdata/` (язык, ECS-демо), `golden/`, `extdemo/` (gog/net), `gogtest/` (gog-компоненты), `gogen-diff/` (сравнение с `gogen`) |

## Два режима генераторов

1. **Annotation mode** — генератор не вводит новый синтаксис. Он живёт на
   тегах структур, doc-комментариях (`lazy:`) и уже объявленных методах.
   Встроенный `gen/lazy` работает на AST компилятора; `gog` и `net` — уже
   внешние модули `gone.ext`, которые получают материализованный Go-пакет
   через драйвер `gone`.
2. **Syntax mode** — генератор участвует в lowering новых конструкций
   (`type X entity { ... }`) и получает спеки из фронтенда. Здесь живут
   `gen/bits` и `gen/ecs`.

`Modes()` — битовая маска: `bits` — syntax; `lazy` и `operator` —
annotation; `ecs` — syntax и annotation (типы событий `ecs:"event"` в
`.gone`-пакете без сущностей). Старые аннотированные
ECS-структуры (`ecs:"archetype"`) `gen/ecs` не принимает: от hybrid-режима
отказались.

Подробности — [`doc/02.generator.md`](doc/02.generator.md) и
[`doc/14.external-generators.md`](doc/14.external-generators.md).

## Пример GONE-файла

`demo.gone`:

```go
package demo

import "ecs"

type Gold struct {
    Amount int `ecs:"a"`
}

type Player entity {
    Gold *Gold
}

type RichQuery query {
    Gold *Gold
}

type MainWorld world {
    Player
}
```

Компилятор понижает это в обычный Go (см. `test/gone/golden`):

```go
type Player struct {
    ecs.MetaTag `ecs:"archetype"`
    ecs.Archetype
    Gold *Gold
}

type MainWorld struct {
    Player PlayerStorage
}
```

Поле с тегом `ecs:"a"` получает аксессоры на сущности (D38):
`e.Amount()`, `e.SetAmount(v)`, для поля `Target ecs.Ref[T]` —
`e.Target()`, `e.TargetRef()`, `WithTarget`, `SetTarget`, `DeferTarget`,
`ResetTarget`. Тег добавляет только методы и не входит в хеш
схемы, поэтому версию типа не меняет.

Использование:

```go
w := NewMainWorld()
e := w.Player.Make()
e.SetAmount(10)
for e := range w.Player.Enum() {
    fmt.Println(e.Amount())
}
```

GONE — отдельный язык поверх Go (D50 в
[`doc/04.decisions.md`](doc/04.decisions.md)):

- GONE-исходники лежат в файлах `*.gone`, рядом с обычными `*.go` того же
  пакета; `go build`/`go test` компилируют их вместе.
- `entity`, `query`, `world`, `bits` — ключевые слова в `.gone`: как имена
  (переменных, параметров, пакетов) их там использовать нельзя. `math/bits`
  в `.gone` импортируется под другим именем.
- `//gone:operator` действует только в `.gone`; в `.go` это обычный
  комментарий. Операторы, объявленные в `.gone`, работают и из `.go` того же
  пакета, и из других пакетов.
- В `.go` GONE-синтаксиса нет: это обычный Go.
- Тесты пишутся в `_test.go`; `_test.gone` и `import "C"` в `.gone` — ошибка.
- стоковые `gopls`, `go vet`, `gofmt` и `-cover` файлы `.gone` пока не
  видят; vet для пакетов с `.gone` пропускается. Для редактора есть
  gonepls ([`doc/15.editor.md`](doc/15.editor.md)).
- Импорт runtime (`ecs`) — явный (D12).
- `gog`/`net` — не часть языка и не часть компилятора: их запускает драйвер
  `gone` на материализованном пакете; см.
  [`doc/14.external-generators.md`](doc/14.external-generators.md).

## Синхронизация с upstream

```sh
git remote add upstream https://go.googlesource.com/go   # один раз
gone/scripts/sync-upstream.sh upstream/release-branch.go1.28 --apply
```

Скрипт делает rebase, проверяет хуки и прогоняет тесты. Сеть он не трогает
вообще: `git fetch upstream --tags` выполняется тобой отдельно и явно.

Каждая версия GONE — отдельная ветка `gone-A.B.C` по версии upstream Go
(сейчас `gone-1.27.5`); релизы — теги `goneA.B.C.N`, где `N` — внутренняя
версия GONE (`gone1.27.5.0`). Скрипт запускают на ветке текущей версии: он
создаёт ветку новой. Подробно — [`doc/03.upstream-sync.md`](doc/03.upstream-sync.md).

## Документация

- [`doc/00.architecture.md`](doc/00.architecture.md) — устройство форка и
  конвейера.
- [`doc/01.language.md`](doc/01.language.md) — спецификация GONE-конструкций.
- [`doc/02.generator.md`](doc/02.generator.md) — система генерации.
- [`doc/03.upstream-sync.md`](doc/03.upstream-sync.md) — как переезжать на
  новые версии Go.
- [`doc/04.decisions.md`](doc/04.decisions.md) — журнал решений.
- [`doc/05.verification.md`](doc/05.verification.md) — как проверяем
  сгенерированный код.
- [`doc/06.roadmap.md`](doc/06.roadmap.md) — этапы, статус и критерии
  готовности.
- [`doc/07.ecs-plan.md`](doc/07.ecs-plan.md) — ECS-first план и бэклог.
- [`doc/08.extensions.md`](doc/08.extensions.md) — кодоген как внешняя
  библиотека: словарь вместо грамматики, ABI «факты → текст», драйвер.
- [`doc/09.id-layout.md`](doc/09.id-layout.md) — раскладка `ecs.Id`.
- [`doc/10.operators.md`](doc/10.operators.md) — перегрузка операторов
  `//gone:operator` (D33).
- [`doc/11.inheritance.md`](doc/11.inheritance.md) — наследование сущностей
  и компонентов, `virtual`/`abstract` (D35).
- [`doc/12.defects.md`](doc/12.defects.md) — известные дефекты.
- [`doc/13.save-format.md`](doc/13.save-format.md) — формат сейва ECS.
- [`doc/14.external-generators.md`](doc/14.external-generators.md) — внешние
  генераторы и драйвер `gone`: материализация, gog/net, протокол.
- [`doc/15.editor.md`](doc/15.editor.md) — редактор: gonepls, манифест
  `.gone/overlay.json`, расширение VS Code.
- [`doc/16.install.md`](doc/16.install.md) — установка, архивы и пакеты
  msi/pkg/deb/rpm, `gonedist`.
- [`doc/17.gonepls.md`](doc/17.gonepls.md) — как собрать gonepls.

Оглавление с краткими описаниями — [`doc/README.md`](doc/README.md).
