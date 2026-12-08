# Рефакторинг: драйвер `cmd/gone`, `gone/ext`, хуки, скрипты, портированные библиотеки

Снимок: после D81, сверено 2026-12-08. Сделанные пункты удалены: D10 (D73, `scanArgs`), H1 (D73, хук откачен), H4 и H5 (D73, манифест и `check-hooks.sh`), D1, D2, D4–D6, D9, D11, H2, H3, H6 (D81), E3 (`sdk.GOROOT` удалён); D8 больше не воспроизводится. D7 снят: `if d.goCmd == ""` достижим, тесты собирают `driver` без `goCmd`.

Пометки: **[grep]** — проверено grep или `go list`; **[чт]** — вывод по чтению кода.

## 1. Драйвер `src/cmd/gone`
| # | Место | Проблема | Что сделать · риск |
|---|---|---|---|
| D3 | `materialize.go:65` и `depExports` (`:331`) | На каждом раунде заново `go list -deps` и `go list -export` [чт] | Часть топ-1: раунды берут разные шаблоны, нужен один `go list -deps` на весь запуск · средний |
| D12 | кэш `materialize-<key>.hash`, `overlay-<key>.json` (`materialize.go:103-104`) | Файлы копятся без GC, удаляет их только `gone clean`. Стабильный overlay для IDE уже есть: `<module>/.gone/overlay.json` [чт] | GC ключей, которых нет в последнем запуске · низкий |
| D13 | `materialize.go` `toolchainID` | Берёт size+mtime бинарников, хотя есть `-V=full` с `gone-content=<id>` (`objabi/flag.go`) [чт] | Брать `go tool compile -V=full` · низкий |

## 2. `gone/ext` и `test/gone`
| # | Место | Проблема | Что сделать |
|---|---|---|---|
| E1 | `gone/ext/cmd/toy-gen` | Нигде не подключён, упоминается только в README [grep] | Удалить или включить в `ext-demo` |
| E2 | `gone/ext/gog/gog.go` | Интерфейсы `Initializer/Preparer/Deferrer` никто не импортирует: методы ищутся по имени [grep] | Удалить или пометить doc-only |
| E4 | `sdk.go:207` `goCommand`, `:391` `envWithOverlay` | Дублируют драйвер (модули разные) [чт] | Описать протокол в одном месте (см. топ-2) |
| E5 | `generate.go:545, 550`; `sdk.go:107` | Overlay передаётся двумя путями: `-overlay` и `GONE_OVERLAY` [чт] | Оставить один |
| E6 | SDK `Load` | Каждый генератор на каждом раунде делает свой `go list -export -deps` [чт] | См. топ-1 |
| E7 | `gogen-diff.sh` + `test/gone/gogen-diff/{gone,gogen,expected.txt}` | Не вызывается из `test.sh`, заменён `gogen-diff/full/check.sh` [grep] | Удалить малую фикстуру или запускать `--check-only` в `test.sh` |

## 3. Хуки `cmd/go` и компилятора
| # | Место | Проблема | Что сделать |
|---|---|---|---|
| H7 | `go/types/gone_operator.go` (723) и `types2/gone_operator.go` (477) | Близнецы, которые поддерживаются вручную [чт] | См. топ-3 |
| H8 | `goneStateFiles` | Список state-файлов продублирован в 3 местах (компилятор `gen/ecs/schema.go:20`, `meta.go:191`; `work/gone.go:24`; `cmd/gone/materialize.go:376`); `state-files.sh` проверяет поведение, а не совпадение констант [grep] | Одна константа + тест |

## 4. Скрипты, `.vscode`, сабмодули
- Блок `GOROOT/PATH/GOCACHE/GOTOOLCHAIN/GOPROXY` скопирован в большинство скриптов. Вынести в `gone/scripts/env.sh`. [grep]
- `sync-upstream.sh:183–195` дублирует `rebuild.sh`, а подсказка на `:118` ссылается на `src/make.bash`. Нужно вызывать `rebuild.sh --quiet`. [grep]
- `gone/patches/` содержит только README, режим `--snapshot` заброшен. Удалить режим или обновить снимки. [grep]
- `ecs-bench.sh`, `gogen-bench.sh`, `ecs-dump.sh`, `ecs-querygen.sh` и `gogen-diff.sh` не вызываются из `test.sh`. Пометить их как ручные или перенести в `gone/scripts/manual/`. [grep]
- `test.sh` и `ext-demo.sh` собирают `bin/gone` без `.exe`, из-за чего на Windows в `bin/` лежат пары `gone`/`gone.exe`. `ext-demo.sh` не пересобирает драйвер, если тот уже есть. [grep]
- В `.vscode/launch.json:28` захардкожен путь `/home/igadmg/...`. `refresh-extension.sh` требует `python3` и `rsync`. [чт]
- Сабмодуль `extensions/vscode-gone` откатился: `b368ef3cda` перевёл его с `d2fdb7c` на `66b5c6e` (только грамматика, без language client и настроек `gone.serverPath`/`gone.goroot`/`gone.overlayPath`); `d2fdb7c` — не предок `66b5c6e`. `15.editor.md` описывает client. [grep]
- Названия сабмодуля `tools` (x/tools) и `gone/tools/querygen` легко спутать. gonepls не проверяется ни в `test.sh`, ни в `check-hooks`. [чт]

## 5. Портированные библиотеки в GOROOT (решение за пользователем)
Что реально нужно GONE (`go list -deps ecs lazy xiter gamemath/rect2 gamemath/vector2`): `constraints`, `lazy`, `xiter` (+`internal/xheap`), `gamemath`, `gamemath/{vector2,rect2}`, `goex/{mathex,bitsex,unsafeex,cache,deque,gx,slicesex,gobex,mapsex,contextex,syncex}`. [grep]

Остальное в дереве не используется: только свой пакет, `deps_test.go` и `cmd/api/gone_test.go`. [grep]
- **goex, ≈5.9k строк:** `binaryex`, `maptree`, `mapvector`, `cpp`, `astex`, `async`, `reflectex`, `stringsex`, `anyslice`, `image/colorex`, `errorsex`, `runtimeex`, `netex`, `osex`, `fsex`, `strconvex`, `randex`, `pprofex`, `bufioex`, `sortex`, `timeex`, корневой `goex` (`compare.go` с reflect-`EqualAny`, `cloner.go`, `ringbuffer.go`).
- **gamemath, ≈6.5k строк:** `vector3`, `vector4`, `experiments`, `bvh2`, `circle2`, `line2`, `contains2`, `aabb2`, `transform2`, `projection2`, `mat22`, `intersect2`, `test`.

Что сделать: перенести в модуль mengine, сократить `deps_test.go` и `cmd/api/gone_test.go`. Для GONE риск низкий, но mengine сломается, если берёт эти пакеты из GOROOT.

**Рефлексия.** Остался только `goex/gobex` (форк gob на reflect). В не-тестовом коде `ecs` он нужен лишь `schema.go:256–266` (`Schema.Save`/`LoadSchema`, вызываются только из тестов); генерированный код и `save_worlds.go` работают через `ecs.Encoder`/`ecs.Decoder`. Если перевести эти две сигнатуры на интерфейсы, `ecs` отвяжется от gobex, и gobex (вместе с `gx`) можно вынести из GOROOT.

## Топ-4 структурных рефакторинга
1. **Один `go list` на запуск драйвера.** Снимок `listed` передаётся в materialize и генераторам (D3, E6).
2. **Явный контракт драйвер ↔ компилятор ↔ SDK.** Формат overlay, `materialize.json` v2, заголовок «Code generated by gone.ext/», state-файлы, `sanitize` — описать в одной спецификации и проверить тестом на совпадение констант (H8, E4).
3. **Генерировать `go/types/gone_operator.go` из `types2`** через механизм `generate_test.go` с явными исключениями (~1200 строк ручных близнецов).
4. **Оставить в GOROOT только нужное GONE.** Отвязать `ecs` от `*gobex.Encoder`, вынести ≈12k строк. Плюс общий `env.sh` для скриптов.
