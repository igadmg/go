# Рефакторинг: рантайм `src/ecs` и генератор `cmd/compile/internal/gone`

«Нет вызовов» означает, что grep по `src/`, `gone/` и `test/` (`*.go`, `*.gone`, golden) ничего не нашёл. Внешний игровой проект (mengine) в поиск не входил: экспортированное API, например Grid, может использоваться там. Выборочно перепроверены `Mature`, `StorageSeq/Of`, `SetMainWorld`, `StorageByType`, `BumpChanged`: подтверждено.

**Пересверено 2026-12-07** после `22a7c81791` (XRef/`_store`) и незакоммиченных D61 (новый) и D63 (страницы блоков). Сделано: C1, C8. Изменились: A11, A12, B1–B3 (см. пометки) и новый раздел E.

## A. Мёртвый код рантайма (низкий риск)
| # | Где | Что | Действие |
|---|-----|-----|----------|
| A1 | `save_compat.go` целиком (`Packer`, `StorageI`, `StorageSeq`, `StorageOf`) | Вызовов нет. `StorageI` в генераторе — другой тип (`<Entity>StorageI`) | ✅ удалено (O3) |
| A2 | `main_world.go` (`SetMainWorld`/`MainWorld`) | `SetMainWorld` не вызывается. Единственный потребитель — A1 | ✅ удалено (O3) |
| A3 | ~~`storageByType`, `StorageByType`, ветка в `UnregisterStorage`~~ | Вызовов нет | ✅ удалено (`e33328ca23`) |
| A4 | ~~`sameStorage`~~ | После D62 это просто `a == b` | ✅ встроено (`e33328ca23`) |
| A5 | `BaseStorage.age`, `AgeT`, `Mature`, `Age`; `query.go:24-70` (`QueryType`, `QueryCache*`) | `Mature` не вызывается, поэтому age всегда 0 и кэш запросов не работает | Удалить (~70 строк) вместе с `TestBaseStorage_Age` |
| A6 | `ecs.go`: `With` (пустая заглушка), `RefId`, `Saver`/`Loader` (держат зависимость от gobex), `EcsSignature`, `RequestRegisterTypes`, закомментированный `//type Query` | Вызовов нет | Удалить. Исправить опечатку `EcsPacakagesByName`; `registeredTypes []any` → `[]*TypeId` |
| A7 | `package.go:61` `Package.Register` + метод `PackageI.Register` | Compatibility shim, вызовов нет | Удалить |
| A8 | `schema.go:167` `BumpChanged` | Алиас `Reconcile`, используется только в тесте | Удалить, тест перевести на `Reconcile` |
| A9 | `ref.go:45-92`: `IsReferable`, `IsAllocatable`, `IsLoadable`, `IsClearable`, `IsTransient*`, `IsEntity`, `HasId`; `archetype.go:7` `ArchetypeI`; `desc.go:147-155` `HasFields`/`HasDesc` | Интерфейсы до D40, вызовов нет (`IsFreeable`/`IsStorable`/`IsDeferable` используются gog, их оставить) | Удалить (~60 строк) |
| A10 | `storage.go`: `Cast`, `BaseStorageReserve/Allocate/Append`, `AllEntityIds`, `EntitiesSeq`; `ref.go`: `IndexedEnum`, `EnumSeq`, `EnumSeq2`; `ref_pool.go`: `GetFromPool`, `IsPooled`, `StoreSeq`; `world.go`: `GetFrameTime` | Вызовов в дереве нет | Удалить (~100 строк) после проверки mengine |
| A11 | `grid.go` + `remap_runtime.go` для него | Пользователей нет, кроме тестов `ecs`. **`ReadGrid` исправлен (N3):** читает страницу блока через `ComponentStorage.Block`. Было после D63: `ReadGrid` читает сырой `deque` по `id.GetIndex()` и для блока (а Grid — это блок) неверен | Либо удалить, либо переписать поверх страницы блока: `ComponentStorage.Block(loc) []T` даёт Grid без копирования |
| A12 | `storage.go`: `RestoreID`, `RestoreIDs`, `FinishRestore` | **После D61:** загрузка идёт через `reissue`; `RestoreID` в рантайме больше не вызывается (только тесты), `RestoreIDs` — обёртка над `reissue` | Удалить `RestoreID`; `RestoreIDs`/`FinishRestore` сделать внутренними; переписать 15 обращений в `fixes_test.go` |

## B. Save/Load: пути, вытесненные D57/D60/D62
| # | Что | Действие · риск |
|---|-----|-----------------|
| B1 | ✅ D68. Позиционный Load. Каждый мир реализует `EcsLoadNamed`, `EcsLoad` — лишь обёртка. Ветки `save_worlds.go:198-207` и вызов в `:222` мертвы | `EcsLoadNamed` → в `SavableWorld`, удалить `EcsLoad`/`StoragesLoader` · низкий |
| B2 | ✅ D68. API сохранения уровня storage (`Save`, `Load`, `LoadRemap`, `EcsLoadPrepare`; `generator.go:986, 1027`). Эти методы вызывают только друг друга, при этом `Save` пакует все миры (R18 в ревью) | Удалить 4 метода на сущность: golden сократится · низкий |
| B3 | ~~Чтение формата 5~~ | ✅ D74: читается только формат 6, ветка `all` в генераторе удалена |
| B4 | ~~Две таблицы storage~~ | ✅ `e33328ca23`: надгробия в плотной таблице, `sync.Map` удалён, `PackWorlds` обходит таблицы; `StorageFor` встраивается (стоимость 41) |

## C. Генератор
| # | Что | Действие |
|---|-----|----------|
| C1 | **Сделано (не закоммичено):** ветка удалена из gen/ecs и gog, документы и комментарии вычищены. Было: Остатки typed XRef: `gen/ecs/as.go:23, 57-59, 339 (asTypedRef), 434-440`; `clear_refs.go:234, 241`; `ecs/ref.go:112-114`; `gone/ext/gog/gen/owned.go:68-100`. **Баг:** пользовательский тип `XRef` молча считается типизированной ссылкой | Удалить (~60 строк) |
| C2 | `reflect.StructTag(...).Get("ecs")` разбирается в 6 местах (`event.go:34`, `generator.go:719, 1591`, `inherit_import.go:110`, `gone/inherit.go:140`, `lower.go:310`, + `ecsTagHas` в gog), и разбор опций уже расходится | Одна функция `gone.ParseECSTag(raw) ECSTag` |
| C3 | Импорты обходятся 8 раз (`imports.go:23`, `lower.go:192`, `generator.go:1293`, `as.go:572/616/634`, `lazy.go:242`, `dump.go:265`). Связано с R9 и O9 | Тип `gone.FileImports` (path↔alias, dot/blank, `Ensure`) |
| C4 | Дубли: `line(pos,b)` ×4 (у operator другой порядок аргументов); `sortStrings`/`sortedKeys`; `embeddedName`/`embeddedFieldName` | Вынести в `gone`, использовать `slices.Sorted(maps.Keys)` |
| C5 | **Сделано:** `ClearSaveRefs` вызывает `EcsRemapIds(→ InvalidId)`, свой обход удалён. Было: Два обхода полей с Id: полный `remapGen.emit` (D62) и упрощённый `clear_refs.go:231-299` (только `Ref`/`[]Ref`). D55 пропускает Ref в мапах, массивах и вложенных структурах | `ClearSaveRefs` построить на классификаторе `remapGen` · средний |
| C6 | `NeedsTypes()==false` у всех генераторов, поэтому Oracle и shallow types2 не нужны | Удалить (см. H2 в `04-refactoring-driver-ext-hooks.md`) |
| C7 | `emit.go:185-194` — TODO про шаблоны `.go.el`, которых нет | Удалить комментарий |

| C8 | **Сделано (не закоммичено):** поле удалено; gog и net ищут сущность по MetaTag, storage по имени. Было: Поле `_store` в каждой сущности (`lower.go:91 addEntityStore`, `inherit.go:240-256 storeType/renderBaseAssignments`, `generator.go:932`, исключения `as.go:216`, `generator.go:215`, `inherit_import.go:151`) | Пишется в `entityAt` (`e._store = s`, для базовых — по всей цепочке), но нигде не читается: grep по дереву и golden. Это остаток typed XRef (D40), а не отдельное решение. Стоит 8–16 байт на каждый хэндл и одну запись на каждый `Get` | Удалить вместе с C1 |

## E. После D61 (новый) и D63 (страницы блоков)
| # | Что | Действие · риск |
|---|-----|-----------------|
| E1 | **Сделано.** `BaseStorage.Loc` делает два бинарных поиска (`blockAt`, затем `StateIndex`) на каждом `entityAt` | Один проход по `BlockIndex`; замер `ecs-bench.sh` · низкий |
| E2 | **Сделано.** `ordinaryNumbers()` вызывается трижды за пак, каждый раз O(id_last) | Считать один раз в `planPack`, хранить в `packPlan` · низкий |
| E3 | `goex/deque.ReserveBlock` закомментирован | Удалить: страницы блоков теперь в `ComponentStorage` · ноль |
| E4 | `ComponentStorage.Item(i)`/`Len()` теперь про слоты обычных сущностей, а не про номер Id | Переименовать (`Slot`, `Slots`), чтобы старый смысл `Item(id.GetIndex())` не компилировался молча · низкий |
| E5 | `block.shift` и `StateIndex` — две формы одного «сколько номеров блоков до n» | Оставить одну; `ordinaryNumbers` и `Loc` выражаются через неё · низкий |
| E6 | `IdRemap` теперь несёт и перевод type/world, и таблицу reissue (`numbers`) | Разделить: `IdRemap` (заголовок сейва) и `LoadTable` (Id сущностей) · средний |
| E7 | `denseLayout` в `save_worlds.go` повторяет обход `blocks` из `SavedBlocks`/`EntityIds` | Одна функция раскладки сейва в `storage.go` · низкий |
| E8 | `Ref[T].Load` → `T.EcsLoad` → `s.load` → `s.entityAt`: сущность (Id + указатели на компоненты, у `Mover` ~40 байт) обнуляется и возвращается по значению через 4 уровня; `t.EcsLoad` в generic-е — косвенный вызов через словарь, не встраивается. `MoverRefs` после `e33328ca23`: 423 µs против 306 µs до D63/XRef (часть разницы — цена отказа от кэша storage в ссылке, кэш не возвращать) | Свести `EcsLoad`/`load`/`entityAt` в один уровень: `EcsLoad` сам проверяет `IsCurrent` и собирает сущность; сгенерированные `load`/`As<X>` — тонкие обёртки. Golden поменяется; замер `ecs-bench.sh` · низкий, **отложено** |

Открытые TODO по дизайну (оставить): `ref.go:219` (Defer → Dispose?), `world.go:72` (AddSystem).

## D. Тесты, привязанные к уходящему API
- `fixes_test.go`: 17 обращений к `RestoreID/RestoreIDs/FinishRestore/TakeFromPool`. Переписать через `PrepareRestore` или Save/Load.
- `schema_test.go:44` (`BumpChanged`), `TestBaseStorage_Age`.

## Топ-5 структурных рефакторингов
1. **Разрезать `gen/ecs/generator.go`** (1608 строк; `Generate` — 544, `renderStorage` — 322) на `collect.go`, `storage.go`, `save.go`, `world.go`, `query.go`. Фазы `Generate` возвращают структуры. Поведение не меняется, регрессии ловит golden.
2. **Единый слой синтаксических утилит в `gone`**: `ParseECSTag`, `FileImports`, `line`, `embeddedName`, сортировки (C2–C4). Около −200 строк, и разбор тегов перестанет расходиться.
3. **Один API сохранения, на уровне мира** (B1–B3): ~~без storage-level Save/Load, без позиционного `EcsLoad`~~ — сделано (D68, golden −332 строки); остаётся формат 5 (B3).
4. **Один реестр storage** (A1–A3, B4): плотная таблица `[MaxWorlds][]any` с надгробиями вместо двух sync.Map, плотной таблицы и MainWorld.
5. **Общий visitor «где в типе лежат Id»** (C1, C5 + R6/R7/R8 из ревью): один классификатор для `EcsRemapIds`, `EcsCloneIds`, `ClearSaveRefs` и аксессоров `as.go`.

Объём чистки без изменения поведения (A1–A12, C1, C4, C7) — около 700 строк. Делать отдельными коммитами, после каждого гонять `test.sh` и golden.
