# Рефакторинг: драйвер `cmd/gone`, `gone/ext`, хуки, скрипты, портированные библиотеки

Снимок: HEAD `d4f3ce8d8e` (D74), сверено 2026-12-08. Сделанные пункты удалены: D10 (D73, `scanArgs`), H1 (D73, хук откачен), H4 и H5 (D73, манифест и `check-hooks.sh`); D8 больше не воспроизводится.

Пометки: **[grep]** — проверено grep или `go list`; **[чт]** — вывод по чтению кода.

## 1. Драйвер `src/cmd/gone`
| # | Место | Проблема | Что сделать · риск |
|---|---|---|---|
| D1 | `generate.go:155` | Финальный `removeStale(prev,next,known)` избыточен: объединение `round.pkgs` равно `known`, а вызов делает лишний `go list ./...` [чт] | Удалить вызов · низкий |
| D2 | `generate.go:404` `removeStale` | Каждый вызов делает `go list ./...` заново, хотя `scope` уже передаётся [чт] | Брать `dirs` из `listed` · низкий |
| D3 | `materialize.go:65` | На каждом раунде заново `go list -deps` [чт] | Передавать `listed` · средний |
| D4 | `blankGenerated` (`materialize.go:438, 469`), `sourceHash` | `blankGenerated` дважды за раунд, `sourceHash` читает файлы std [чт] | Считать один раз, пропускать `Standard/Goroot` · низкий |
| D5 | `materialize.go:244, 283` | Чтение `materialize.json` (`Format!=1`) написано дважды [чт] | `readManifest()` · низкий |
| D6 | `driver.go:58, 87` | Повторный `os.Getwd()` [чт] | `d.root = cwd` · ноль |
| D7 | `materialize.go:405` | `if d.goCmd == ""` недостижим: `newDriver` всегда заполняет `goCmd` [чт] | Удалить · ноль |
| D9 | `generate.go:512–525` | `build` и `test` совпадают [чт] | Общая функция · ноль |
| D11 | `generate.go:43` | `generatorState.Version` пишется, но `loadState` его не проверяет [grep] | Проверять в `loadState` или удалить |
| D12 | кэш `materialize-<key>.hash`, `overlay-<key>.json` | Файлы копятся без GC, у gonepls нет стабильного пути к overlay [чт] | Один overlay на модуль · средний |
| D13 | `materialize.go` `toolchainID` | Берёт size+mtime бинарников, хотя есть `-V=full` с `gone-content=<id>` (`objabi/flag.go`) [чт] | Брать `go tool compile -V=full` · низкий |

## 2. `gone/ext` и `test/gone`
| # | Место | Проблема | Что сделать |
|---|---|---|---|
| E1 | `gone/ext/cmd/toy-gen` | Нигде не подключён, упоминается только в README [grep] | Удалить или включить в `ext-demo` |
| E2 | `gone/ext/gog/gog.go` | Интерфейсы `Initializer/Preparer/Deferrer` никто не импортирует: методы ищутся по имени [grep] | Удалить или пометить doc-only |
| E3 | `sdk.go:439` `GOROOT()` | Не вызывается [grep] | Удалить |
| E4 | `sdk.go` `goCommand`/`envWithOverlay` | Дублируют драйвер (модули разные) [чт] | Описать протокол в одном месте (см. топ-2) |
| E5 | `generate.go:322` | Overlay передаётся двумя путями: `-overlay` и `GONE_OVERLAY` [чт] | Оставить один |
| E6 | SDK `Load` | Каждый генератор на каждом раунде делает свой `go list -export -deps` [чт] | См. топ-1 |
| E7 | `gogen-diff.sh` + `test/gone/gogen-diff/{gone,gogen,expected.txt}` | Не вызывается из `test.sh`, заменён `gogen-diff/full/check.sh` [grep] | Удалить малую фикстуру или запускать `--check-only` в `test.sh` |

## 3. Хуки `cmd/go` и компилятора
| # | Место | Проблема | Что сделать |
|---|---|---|---|
| H2 | `noder/gone.hook.go` (`goneShallowCheck`, `goneOracle`), `gone/oracle.go`, `Generator.NeedsTypes`, `Plan.NeedsTypes` | Все генераторы возвращают `NeedsTypes=false`; в `14.external-generators.md` сказано, что Oracle не нужен [grep] | Удалить вместе с `TestGoneShallowCheckOracle`; `goneImporter` оставить |
| H3 | `base/flag.go:133, 135` | `-gone-dump-gen` и `-gone-write-gen` делают одно и то же [чт] | Оставить один флаг |
| H6 | `work/gone.go:44–45` | В комментарии 3 dump-флага, в `goneDumpFlags` 4 (`gone-materialize`) [grep] | Исправить |
| H7 | `go/types/gone_operator.go` (723) и `types2/gone_operator.go` (477) | Близнецы, которые поддерживаются вручную [чт] | См. топ-4 |
| H8 | `goneStateFiles` | Список state-файлов продублирован в 3 местах (компилятор, `work/gone.go:24`, `cmd/gone/materialize.go`) [grep] | Одна константа + тест |

## 4. Скрипты, `.vscode`, сабмодули
- Блок `GOROOT/PATH/GOCACHE/GOTOOLCHAIN/GOPROXY` скопирован в большинство скриптов. Вынести в `gone/scripts/env.sh`. [grep]
- `sync-upstream.sh:187–193` дублирует `rebuild.sh`, а подсказка на `:118` ссылается на `src/make.bash`. Нужно вызывать `rebuild.sh --quiet`. [grep]
- `gone/patches/` содержит только README, режим `--snapshot` заброшен. Удалить режим или обновить снимки. [grep]
- `ecs-bench.sh`, `gogen-bench.sh`, `ecs-dump.sh`, `ecs-querygen.sh` и `gogen-diff.sh` не вызываются из `test.sh`. Пометить их как ручные или перенести в `gone/scripts/manual/`. [grep]
- `test.sh` и `ext-demo.sh` собирают `bin/gone` без `.exe`, из-за чего на Windows в `bin/` лежат пары `gone`/`gone.exe`. `ext-demo.sh` не пересобирает драйвер, если тот уже есть. [grep]
- В `.vscode/launch.json:28` захардкожен путь `/home/igadmg/...`. `refresh-extension.sh` требует `python3` и `rsync`. [чт]
- Названия сабмодуля `tools` (x/tools) и `gone/tools/querygen` легко спутать. gonepls не проверяется ни в `test.sh`, ни в `check-hooks`. [чт]

## 5. Портированные библиотеки в GOROOT (решение за пользователем)
Что реально нужно GONE (`go list -deps ecs lazy xiter gamemath/rect2 gamemath/vector2`): `constraints`, `lazy`, `xiter` (+`internal/xheap`), `gamemath`, `gamemath/{vector2,rect2}`, `goex/{mathex,bitsex,unsafeex,cache,deque,gx,slicesex,gobex,mapsex,contextex,syncex}`. [grep]

Остальное в дереве не используется: только свой пакет, `deps_test.go` и `cmd/api/gone_test.go`. [grep]
- **goex, ≈5.9k строк:** `binaryex`, `maptree`, `mapvector`, `cpp`, `astex`, `async`, `reflectex`, `stringsex`, `anyslice`, `image/colorex`, `errorsex`, `runtimeex`, `netex`, `osex`, `fsex`, `strconvex`, `randex`, `pprofex`, `bufioex`, `sortex`, `timeex`, корневой `goex` (`compare.go` с reflect-`EqualAny`, `cloner.go`, `ringbuffer.go`).
- **gamemath, ≈6.5k строк:** `vector3`, `vector4`, `experiments`, `bvh2`, `circle2`, `line2`, `contains2`, `aabb2`, `transform2`, `projection2`, `mat22`, `intersect2`, `test`.

Что сделать: перенести в модуль mengine, сократить `deps_test.go` и `cmd/api/gone_test.go`. Для GONE риск низкий, но mengine сломается, если берёт эти пакеты из GOROOT.

**Рефлексия.** Остался только `goex/gobex` (форк gob на reflect). В не-тестовом коде `ecs` он нужен лишь `schema.go:261–266` (`Schema.Save`/`LoadSchema`, вызываются только из тестов); генерированный код и `save_worlds.go` работают через `ecs.Encoder`/`ecs.Decoder`. Если перевести эти две сигнатуры на интерфейсы, `ecs` отвяжется от gobex, и gobex (вместе с `gx`) можно вынести из GOROOT.

## Топ-5 структурных рефакторингов
1. **Один `go list` на запуск драйвера.** Снимок `listed` передаётся в materialize, removeStale и генераторам (D1–D4, E6).
2. **Явный контракт драйвер ↔ компилятор ↔ SDK.** Формат overlay, `materialize.json` v1, заголовок «Code generated by gone.ext/», state-файлы, `sanitize` — описать в одной спецификации и проверить тестом на совпадение констант (H8, E4, D5).
3. **Убрать спекулятивную расширяемость компилятора.** Shallow check/Oracle и дублирующий флаг (H2, H3). Это уменьшит upstream-дифф.
4. **Генерировать `go/types/gone_operator.go` из `types2`** через механизм `generate_test.go` с явными исключениями (~1200 строк ручных близнецов).
5. **Оставить в GOROOT только нужное GONE.** Отвязать `ecs` от `*gobex.Encoder`, вынести ≈12k строк. Плюс общий `env.sh` для скриптов.
