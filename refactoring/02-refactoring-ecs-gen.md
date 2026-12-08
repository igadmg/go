# Рефакторинг: рантайм `src/ecs` и генератор `cmd/compile/internal/gone`

Снимок: после D81, сверено с кодом 2026-12-08. Сделанные пункты (A1–A10, A12, A13, B1–B4, C1, C4–C8, E1–E5, E7) удалены. C4: `sortStrings` заменён на `slices.Sort`; `embeddedName` и `embeddedFieldName` — не дубли (первый берёт только T, встроенный по значению), различие записано в комментарии.

«Нет вызовов» означает, что grep по `src/`, `gone/` и `test/` (`*.go`, `*.gone`, golden) ничего не нашёл. Внешний игровой проект (mengine) в поиск не входил: экспортированное API, например Grid, может использоваться там.

## A. Мёртвый код рантайма (низкий риск)
| # | Где | Что | Действие |
|---|-----|-----|----------|
| A11 | `grid.go` + `remap_runtime.go` для него | Пользователей нет, кроме тестов `ecs`. `ReadGrid` читает страницу блока через `ComponentStorage.Block` | Решение за пользователем: удалить или переписать Grid поверх страницы блока (`ComponentStorage.Block(loc) []T`, без копирования) |

## C. Генератор
| # | Что | Действие |
|---|-----|----------|
| C2 | `reflect.StructTag(...).Get("ecs")` разбирается в 8 местах (gen/ecs ×5, gone ×2, net ×1), gog — своим `lookupStructTag` (`gog/gen/tag.go:59`); разбор опций расходится | Одна функция `gone.ParseECSTag(raw) ECSTag` |
| C3 | Импорты файла обходятся во многих местах (`imports.go`, `imports_add.go`, `lower.go`, `gen/ecs/generator.go`, `gen/lazy/lazy.go`, `dump.go`) | Тип `gone.FileImports` (path↔alias, dot/blank, `Ensure`) |

## E. После D61/D63
| # | Что | Действие · риск |
|---|-----|-----------------|
| E6 | `IdRemap` несёт и перевод type/world, и таблицу reissue (тип `remap.go:75`, `numbers` `:82`) | Разделить: `IdRemap` (заголовок сейва) и `LoadTable` (Id сущностей) · средний |
| E8 | `Ref[T].Load` → `T.EcsLoad` → `s.load` → `s.entityAt`: сущность (Id + указатели на компоненты, у `Mover` ~40 байт) обнуляется и возвращается по значению через 4 уровня; `t.EcsLoad` в generic-е — косвенный вызов через словарь, не встраивается. `MoverRefs` после `e33328ca23`: 423 µs против 306 µs до D63/XRef (часть разницы — цена отказа от кэша storage в ссылке, кэш не возвращать) | Свести `EcsLoad`/`load`/`entityAt` в один уровень: `EcsLoad` сам проверяет `IsCurrent` и собирает сущность; сгенерированные `load`/`As<X>` — тонкие обёртки. Golden поменяется; замер `ecs-bench.sh` · низкий, **отложено** |

Открытые TODO по дизайну (оставить): `ref.go:188` (Defer → Dispose?), `world.go:66` (AddSystem).

## Структурные рефакторинги
1. **Разрезать `gen/ecs/generator.go`** (1576 строк) на `collect.go`, `storage.go`, `save.go`, `world.go`, `query.go`. Фазы `Generate` возвращают структуры. Поведение не меняется, регрессии ловит golden.
2. **Единый слой синтаксических утилит в `gone`**: `ParseECSTag`, `FileImports` (C2, C3). Разбор тегов перестанет расходиться.
3. **Общий visitor «где в типе лежат Id»**: `EcsRemapIds`, `EcsCloneIds` и `ClearSaveRefs` уже на одном классификаторе (D64); остаются аксессоры `as.go`.

Чистку без изменения поведения делать отдельными коммитами, после каждого гонять `test.sh` и golden.
