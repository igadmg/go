# Рефакторинг: драйвер `cmd/gone`, `gone/ext`, хуки, скрипты, портированные библиотеки

Пометки: **[grep]** — проверено grep или `go list`; **[чт]** — вывод по чтению кода.

**Пересверено 2026-12-07.** Сегодняшние изменения (новый D61, D63, `22a7c81791`) драйвер, хуки и скрипты не затронули: все пункты D1–D13, E1–E7, H1–H8 и §4–§5 остаются открытыми. Исключения:
- **gog (`22a7c81791`):** генератор gog ищет storage сущности по MetaTag и имени `<Name>Storage`. E2 (неиспользуемый пакет `gone.ext/gog`) это не меняет.
- **Скрипты (§4):** в `ecs-dump.sh` исправлена раскладка дампа на Windows (путь от `go list` переводится через `cygpath`), не закоммичено. Других скриптов, которые берут `{{.Dir}}` из `go list`, нет.

## 1. Драйвер `src/cmd/gone`
| # | Место | Проблема | Что сделать · риск |
|---|---|---|---|
| D1 | `generate.go:136` | Финальный `removeStale(prev,next,known)` избыточен: объединение `round.pkgs` равно `known`, а вызов делает лишний `go list ./...` [чт] | Удалить вызов · низкий |
| D2 | `generate.go:385` `removeStale` | Каждый вызов делает `go list ./...` заново [чт] | Передавать `dirs` из `listed` · низкий |
| D3 | `materialize.go:62` | На каждом раунде заново `go list -deps` [чт] | Передавать `listed` · средний |
| D4 | `blankGenerated`, `sourceHash` | Читают все GoFiles `-deps`, включая std; `blankGenerated` дважды за раунд [чт] | Пропускать `Standard/Goroot`, считать один раз · низкий |
| D5 | `materialize.go:219, 249` | Чтение `materialize.json` (`Format!=1`) написано дважды [чт] | `readManifest()` · низкий |
| D6 | `driver.go:83-89` | Повторный `os.Getwd()` [чт] | `d.root = cwd` · ноль |
| D7 | `materialize.go:313` | `if d.goCmd == ""` недостижим [чт] | Удалить · ноль |
| D8 | `generate.go:451` | Повторная сортировка [чт] | Удалить · ноль |
| D9 | `generate.go:484-503` | `build` и `test` совпадают; проверка файлового режима продублирована [чт] | `buildLike(verb)`, `fileMode()` · низкий |
| D10 | `args.go:9` | Неверный комментарий (имена хранятся с `-`); цикл продублирован в `packageArgs`/`runTarget`; нет `-C` [grep] | Исправить, общий итератор · низкий |
| D11 | `generate.go:44` | `generatorState.Version` пишется, но не читается [grep] | Проверять в `loadState` или удалить |
| D12 | кэш `materialize-<key>.hash`, `overlay-<key>.json` | Файлы копятся без GC, у gonepls нет стабильного пути к overlay [чт] | Один overlay на модуль · средний |
| D13 | `materialize.go:306` `toolchainID` | Берёт size+mtime бинарников, хотя есть `-V=full` с `gone-content=<id>` (`objabi/flag.go:232`) [чт] | Брать `go tool compile -V=full` · низкий |

## 2. `gone/ext` и `test/gone`
| # | Место | Проблема | Что сделать |
|---|---|---|---|
| E1 | `gone/ext/cmd/toy-gen` | Нигде не подключён, упоминается только в README [grep] | Удалить или включить в `ext-demo` |
| E2 | `gone/ext/gog/gog.go` | Интерфейсы `Initializer/Preparer/Deferrer` никто не импортирует: методы ищутся по имени [grep] | Удалить или пометить doc-only |
| E3 | `sdk.go:431` `GOROOT()` | Не вызывается [grep] | Удалить |
| E4 | `sdk.go:184-240` | `listPackage`/`goCommand`/`envWithOverlay` дублируют драйвер (модули разные) [чт] | Описать протокол в одном месте (см. топ-2) |
| E5 | `generate.go:292` | Overlay передаётся двумя путями: `-overlay` и `GONE_OVERLAY` [чт] | Оставить один |
| E6 | SDK `Load` | Каждый генератор на каждом раунде делает свой `go list -export -deps` [чт] | См. топ-1 |
| E7 | `gogen-diff.sh` + `test/gone/gogen-diff/{gone,gogen,expected.txt}` | Не вызывается из `test.sh`, заменён `gogen-diff/full/check.sh` [grep] | Удалить малую фикстуру или запускать `--check-only` в `test.sh` (~200 строк) |

## 3. Хуки `cmd/go` и компилятора
| # | Место | Проблема | Что сделать |
|---|---|---|---|
| H1 | `work/exec.go:1205` `loadCachedCompiledGoFiles` (f1484f9ab4) | Хук не работает: `srcfiles` собирается на `:836-840` до `append(gofiles, p.GoneFiles...)` (`:957`). Связано с O1 из ревью. [grep] | Откатить хук или добавить `GoneFiles` в `srcfiles` (затрагивает `loadCachedVet`). Рекомендация: откат. ✅ откачен (O1, D73) |
| H2 | `noder/gone.hook.go:127-130, 171-305` (`goneShallowCheck`, `goneOracle`), `gone/oracle.go`, `Generator.NeedsTypes`, `Plan.NeedsTypes` | Все 4 генератора возвращают `NeedsTypes=false`; в `14.external-generators.md:46` сказано, что Oracle не нужен [grep] | Удалить (~250 строк) вместе с `TestGoneShallowCheckOracle`; `goneImporter` оставить |
| H3 | `base/flag.go:132-139` | `-gone-dump-gen` и `-gone-write-gen` делают одно и то же (`gone.hook.go:139`) [чт] | Оставить один флаг |
| H4 | `hooks.manifest` (`base/flag.go`) | Описаны 3 флага, в коде 7 [grep] | Обновить |
| H5 | `syntax/parser.go:30` маркер `parser.comments` | Отсутствует в манифесте; `check-hooks.sh` не ловит лишние маркеры [grep] | Добавить строку и проверку «каждый маркер есть в манифесте» |
| H6 | `work/gone.go:43-45` | В комментарии 3 dump-флага, в коде 4 [grep] | Исправить |
| H7 | `go/types/gone_operator.go` (723) и `types2/gone_operator.go` (477) | Близнецы, которые поддерживаются вручную [чт] | См. топ-4 |
| H8 | `goneStateFiles` | Список state-файлов продублирован в 3 местах (компилятор, `work/gone.go:24`, `cmd/gone/materialize.go:288`) [grep] | Одна константа + тест |

## 4. Скрипты, `.vscode`, сабмодули
- Блок `GOROOT/PATH/GOCACHE/GOTOOLCHAIN/GOPROXY` скопирован в 11 из 13 скриптов. Вынести в `gone/scripts/env.sh` (≈−80 строк). [grep]
- `sync-upstream.sh:184-195` дублирует `rebuild.sh`, а подсказка на `:118` ссылается на `src/make.bash`. Нужно вызывать `rebuild.sh --quiet`. [grep]
- `gone/patches/` содержит только README, режим `--snapshot` заброшен. Удалить режим или обновить снимки. [grep]
- `ecs-bench.sh`, `gogen-bench.sh`, `ecs-dump.sh`, `ecs-querygen.sh` и `gogen-diff.sh` не вызываются из `test.sh`. Пометить их как ручные или перенести в `gone/scripts/manual/`. [grep]
- `test.sh` и `ext-demo.sh` собирают `bin/gone` без `.exe`, из-за чего на Windows в `bin/` лежат пары `gone`/`gone.exe`. `ext-demo.sh` не пересобирает драйвер, если тот уже есть. [grep]
- В `.vscode/launch.json` захардкожен путь `/home/igadmg/...`. `refresh-extension.sh` требует `python3` и `rsync`. [чт]
- Названия сабмодуля `tools` (x/tools) и `gone/tools/querygen` легко спутать. gonepls не проверяется ни в `test.sh`, ни в `check-hooks`. [чт]

## 5. Портированные библиотеки в GOROOT
Что реально нужно GONE (`go list -deps ecs lazy xiter gamemath/rect2 gamemath/vector2`): `constraints`, `lazy`, `xiter` (+`internal/xheap`), `gamemath`, `gamemath/{vector2,rect2}`, `goex/{mathex,bitsex,unsafeex,cache,deque,gx,slicesex,gobex,mapsex,contextex,syncex}`. [grep]

Остальное в дереве не используется: только свой пакет, `deps_test.go` и `cmd/api/gone_test.go`. [grep]
- **goex, ≈5.9k строк:** `binaryex` (3119), `maptree`, `mapvector`, `cpp`, `astex`, `async`, `reflectex`, `stringsex`, `anyslice`, `image/colorex`, `errorsex`, `runtimeex`, `netex`, `osex`, `fsex`, `strconvex`, `randex`, `pprofex`, `bufioex`, `sortex`, `timeex`, корневой `goex` (`compare.go` с reflect-`EqualAny`, `cloner.go`, `ringbuffer.go`).
- **gamemath, ≈6.5k строк:** `vector3`, `vector4`, `experiments`, `bvh2`, `circle2`, `line2`, `contains2`, `aabb2`, `transform2`, `projection2`, `mat22`, `intersect2`, `test`.

Что сделать: перенести в модуль mengine, сократить `deps_test.go:887` и `cmd/api/gone_test.go`. Для GONE риск низкий, но mengine сломается, если берёт эти пакеты из GOROOT.

**Рефлексия после D62.** Остался только `goex/gobex` (форк gob на reflect).
- В не-тестовом коде `ecs` gobex используется в двух местах:
  - `ecs.go:160-166` — интерфейсы `Saver`/`Loader`, пользователей нет;
  - `schema.go:261-266` — `Schema.Save`/`LoadSchema`, вызываются только из тестов.
- Генерированный код и `save_worlds.go` уже работают через `ecs.Encoder`/`ecs.Decoder`.
- Вывод: если заменить эти две сигнатуры на интерфейсы, `ecs` отвяжется от gobex, и gobex (вместе с `gx`) можно вынести из GOROOT. Это и есть следующий шаг «без рефлексии».

Попутно: пустой `ecs.With` (`ecs.go:169`), вероятно, мёртвый код. [чт]

## Топ-5 структурных рефакторингов
1. **Один `go list` на запуск драйвера.** Снимок `listed` передаётся в materialize, removeStale и генераторам (D1–D4, E6).
2. **Явный контракт драйвер ↔ компилятор ↔ SDK.** Формат overlay, `materialize.json` v1, заголовок «Code generated by gone.ext/», state-файлы, `sanitize` — описать в одной спецификации и проверить тестом на совпадение констант (H8, E4, D5).
3. **Убрать спекулятивную расширяемость компилятора.** Shallow check/Oracle, дублирующий флаг, неработающий хук в `exec.go:1205` (H1–H3). Это уменьшит upstream-дифф.
4. **Генерировать `go/types/gone_operator.go` из `types2`** через механизм `generate_test.go` с явными исключениями (~1200 строк ручных близнецов).
5. **Оставить в GOROOT только нужное GONE.** Отвязать `ecs` от `*gobex.Encoder`, вынести ≈12k строк. Плюс общий `env.sh` для скриптов.
