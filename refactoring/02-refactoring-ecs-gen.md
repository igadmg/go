# Рефакторинг: рантайм `src/ecs` и генератор `cmd/compile/internal/gone`

Снимок: HEAD `d4f3ce8d8e` (D74), сверено с кодом 2026-12-08. Сделанные пункты (A1–A7, A9, A10, A12, B1–B4, C1, C5, C7, C8, E1–E4) удалены.

«Нет вызовов» означает, что grep по `src/`, `gone/` и `test/` (`*.go`, `*.gone`, golden) ничего не нашёл. Внешний игровой проект (mengine) в поиск не входил: экспортированное API, например Grid, может использоваться там.

## A. Мёртвый код рантайма (низкий риск)
| # | Где | Что | Действие |
|---|-----|-----|----------|
| A8 | `schema.go:167` `BumpChanged` | Алиас `Reconcile`, используется только в тесте | Удалить, тест перевести на `Reconcile` |
| A9 | `ref.go:18` `HasId` | Интерфейс до D40, вызовов нет (`IsTransient*` используются в `ref.go`, их оставить) | Удалить |
| A11 | `grid.go` + `remap_runtime.go` для него | Пользователей нет, кроме тестов `ecs`. `ReadGrid` читает страницу блока через `ComponentStorage.Block` | Решение за пользователем: удалить или переписать Grid поверх страницы блока (`ComponentStorage.Block(loc) []T`, без копирования) |
| A13 | `package.go:31` | Комментарий ссылается на удалённый `Package.Register` | Исправить комментарий |

## C. Генератор
| # | Что | Действие |
|---|-----|----------|
| C2 | `reflect.StructTag(...).Get("ecs")` разбирается в 8 местах (gen/ecs, gone, noder, gog), разбор опций расходится | Одна функция `gone.ParseECSTag(raw) ECSTag` |
| C3 | Импорты файла обходятся во многих местах (`imports.go`, `lower.go`, `generator.go`, `as.go`, `lazy.go`, `dump.go`) | Тип `gone.FileImports` (path↔alias, dot/blank, `Ensure`) |
| C4 | Дубли: `embeddedName` (`gen/ecs/as.go:283`) и `embeddedFieldName` (`gen/ecs/remap_ids.go:442`); `sortStrings` в `internal/ecsschema/schema.go:72` | Одна функция в `gone`; `slices.Sort` |
| C6 | `NeedsTypes()==false` у всех генераторов, поэтому Oracle и shallow types2 не нужны | Удалить (см. H2 в `04-refactoring-driver-ext-hooks.md`) |

## E. После D61/D63
| # | Что | Действие · риск |
|---|-----|-----------------|
| E5 | `block.shift` и `StateIndex` — две формы одного «сколько номеров блоков до n» | Оставить одну; `ordinaryNumbers` и `Loc` выражаются через неё · низкий |
| E6 | `IdRemap` несёт и перевод type/world, и таблицу reissue (`numbers`, `remap.go:75`) | Разделить: `IdRemap` (заголовок сейва) и `LoadTable` (Id сущностей) · средний |
| E7 | `denseLayout` в `save_worlds.go:289` повторяет обход `blocks` из `SavedBlocks`/`EntityIds` | Одна функция раскладки сейва в `storage.go` · низкий |
| E8 | `Ref[T].Load` → `T.EcsLoad` → `s.load` → `s.entityAt`: сущность (Id + указатели на компоненты, у `Mover` ~40 байт) обнуляется и возвращается по значению через 4 уровня; `t.EcsLoad` в generic-е — косвенный вызов через словарь, не встраивается. `MoverRefs` после `e33328ca23`: 423 µs против 306 µs до D63/XRef (часть разницы — цена отказа от кэша storage в ссылке, кэш не возвращать) | Свести `EcsLoad`/`load`/`entityAt` в один уровень: `EcsLoad` сам проверяет `IsCurrent` и собирает сущность; сгенерированные `load`/`As<X>` — тонкие обёртки. Golden поменяется; замер `ecs-bench.sh` · низкий, **отложено** |

Открытые TODO по дизайну (оставить): `ref.go:192` (Defer → Dispose?), `world.go:66` (AddSystem).

## Структурные рефакторинги
1. **Разрезать `gen/ecs/generator.go`** (1548 строк) на `collect.go`, `storage.go`, `save.go`, `world.go`, `query.go`. Фазы `Generate` возвращают структуры. Поведение не меняется, регрессии ловит golden.
2. **Единый слой синтаксических утилит в `gone`**: `ParseECSTag`, `FileImports`, `embeddedName`, сортировки (C2–C4). Разбор тегов перестанет расходиться.
3. **Общий visitor «где в типе лежат Id»**: `EcsRemapIds`, `EcsCloneIds` и `ClearSaveRefs` уже на одном классификаторе (D64); остаются аксессоры `as.go`.

Чистку без изменения поведения делать отдельными коммитами, после каждого гонять `test.sh` и golden.
