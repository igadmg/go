# GONE — Go Next Entity

Форк Go, в котором фронтенд компилятора расширен GONE-конструкциями, а бэкенд
(IR → SSA → линкер → рантайм) остаётся upstream-овым.

Репозиторий — это **весь** тулчейн: `cmd/go`, `cmd/compile`, стандартная
библиотека. Язык GONE живёт в двух местах:

- новые файлы в `src/cmd/compile/internal/gone/` и
  `src/cmd/compile/internal/syntax/gone.go`;
- небольшой набор хуков в upstream-файлах: [`hooks.manifest`](hooks.manifest).

Документация, скрипты и внешние генераторы лежат в этом каталоге (`gone/`),
чтобы переезд на новый release-branch был дешёвым. Pure-Go поведение
компилятора не меняется.

Язык, ECS, внешние генераторы `gog`/`net` и редактор работают, `mengine`
(ветка `main_gone`) собирается на GONE. Этапы и открытые задачи —
[`doc/06.roadmap.md`](doc/06.roadmap.md).

## Установка

```sh
gone/scripts/install.sh            # macOS, Linux: в ~/.local/share/gone
```

```powershell
powershell -ExecutionPolicy Bypass -File gone\scripts\install.ps1   # Windows: в %LOCALAPPDATA%\Programs\Gone
```

Опции, удаление, архивы и пакеты msi/pkg/deb/rpm —
[`doc/16.install.md`](doc/16.install.md).

## Сборка из дерева

```sh
gone/scripts/rebuild.sh            # тулчейн и gonepls в bin/; повторять после pull
export GOROOT=/path/to/gone
export PATH="$GOROOT/bin:$PATH"
go version                         # go1.27.5
```

Проверка и примеры:

```sh
gone/scripts/test.sh               # все проверки; test.sh -l — список частей
gone/scripts/ecs-demo.sh           # консольный ECS-пример
gone/scripts/ecs-dump.sh           # сгенерированный код примера
gone/scripts/ext-demo.sh           # внешние генераторы gog/net
```

Состав проверок и golden — [`doc/05.verification.md`](doc/05.verification.md).

## Раскладка

| Путь | Назначение |
|---|---|
| `gone/doc/` | документация, оглавление — [`doc/README.md`](doc/README.md) |
| `gone/scripts/` | установка, сборка, проверки, бенчмарки; назначение и опции — в заголовке каждого скрипта |
| `gone/tools/gonedist/` | сборка дистрибутивов |
| `gone/ext/` | модуль `gone.ext`: SDK, `gog`, `net`, `cmd/{gen,gog-gen,net-gen}` |
| `gone/hooks.manifest` | список правок upstream-файлов |
| `gone/upstream.lock` | базовая ветка/коммит/версия upstream |
| `gone/THIRD_PARTY.md` | сторонний код, перенесённый в `GOROOT/src` |
| `src/cmd/compile/internal/gone/` | фронтенд: реестр спеков, lowering, эмиссия, дампы, материализация |
| `src/cmd/compile/internal/gone/gen/` | встроенные генераторы: `bits`, `ecs`, `enum`, `lazy`, `operator` |
| `src/cmd/compile/internal/syntax/gone*.go` | разбор и печать GONE-деклараций, директивы `//gone:` |
| `src/cmd/compile/internal/noder/gone.hook.go` | проводка прохода в конвейер компилятора, регистрация генераторов |
| `src/cmd/compile/gonefmt/` | проверка принтера компилятора на обычном Go; `.gone` форматирует `gone fmt` |
| `src/cmd/gone/` | драйвер внешних генераторов: `generate`, `build`, `install`, `test`, `run`, `vet`, `fix`, `fmt`, `clean`, `list`, `overlay`; остальное передаёт в `go` |
| `src/ecs/` | рантайм ECS, пакет `ecs` |
| `tools/`, `extensions/vscode-gone/` | подмодули: gonepls и расширение VS Code |
| `.vscode/refresh-extension.sh` | ставит расширение из дерева в профиль VS Code; нужны `node` и `npm` |
| `test/gone/` | e2e: `testdata/`, `golden/`, `extdemo/`, `gogtest/`, `goginput/`, `gogen-diff/`, `install/` |

Встроенные генераторы работают внутри компилятора: `bits` и `ecs` получают
новые декларации, `lazy`, `operator` и `enum` — аннотации
([`doc/02.generator.md`](doc/02.generator.md) §1). `gog` и `net` — внешние: их
запускает драйвер `gone` на материализованном пакете
([`doc/14.external-generators.md`](doc/14.external-generators.md)).

## Пример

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

Компилятор понижает это в обычный Go (полный вывод — `test/gone/golden`):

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

Поле с тегом `ecs:"a"` получает аксессоры на сущности:

```go
w := NewMainWorld()
e := w.Player.Make()
e.SetAmount(10)
for e := range w.Player.Enum() {
    fmt.Println(e.Amount())
}
```

GONE-код пишется в файлах `*.gone` рядом с `*.go` того же пакета; там
`entity`, `query`, `world`, `bits`, `void` и `none` — ключевые слова. В `.go`
остаётся обычный Go. Язык описан в [`doc/01.language.md`](doc/01.language.md).
Собирают и проверяют такой модуль командой `gone`: `gone build`, `gone test`,
`gone run`, `gone vet`, форматируют — `gone fmt`. Инструменты стокового Go файлы
`.gone` не видят; для редактора есть gonepls
([`doc/15.editor.md`](doc/15.editor.md)).

## Версии и upstream

Каждая версия GONE — ветка `gone-A.B.C` по версии upstream Go, релизы — теги
`goneA.B.C.N`. Переезд на новый Go делает `gone/scripts/sync-upstream.sh`
([`doc/03.upstream-sync.md`](doc/03.upstream-sync.md)).
