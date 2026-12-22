# Рефакторинг: рантайм `src/ecs`, генераторы и фронтенд компилятора

Снимок: после D98, `0a7e1fca39`, 2026-12-22. Ошибки — в [01](01-review-findings.md), порядок работ — в [05](05-plan.md). Номера S1–S11 общие для 02 и 04.

«Нет вызовов» — grep по `src/`, `gone/` и `test/` и `deadcode` ничего не нашли. Внешний игровой проект (mengine) в поиск не входил: перед удалением экспортированного API проверить его.

## Структурные рефакторинги

| # | Что сейчас | Что сделать | Закрывает |
|---|---|---|---|
| S1 | Сопоставление «сущность — запрос» написано трижды: генератор для мира, генератор для запроса, querygen. Выпуск строк запроса в querygen продублирован. Копии уже разошлись (`optional`, группы) | Один пакет сопоставления над метаданными, общий для компилятора и querygen; `Flags` и группа — в `0.gone_meta.json`. Тест: одна таблица случаев на оба пути | R48, R67, R72 |
| S2 | Состояние номеров storage (`packedGen` и соседние поля) копируется поле за полем в `freedCopy` и `inheritIds`; забытое поле дало R42 | Одна структура `idState` и один метод копирования. Тест: Save → Destroy → New → Save | R42 |
| S3 | `EntityIds`, `Enum`, `Each` и `SavedBlocks` обходят блоки каждый по-своему, правила изменения при обходе не записаны | Один курсор, который переживает создание и удаление; правило — в документации `ecs` | R79, R80 |
| S4 | Хуки `Store`, `Restore`, `Defer`, `With`, `Enum` по-разному поступают с протухшей ссылкой | Один внутренний помощник «сущность или обнулить ссылку» | R81, R86 |
| S5 | Обход компонентов сущности написан шесть раз (DTO, схема, remap, ClearSaveRefs, аксессоры, наследование) с разными правилами для алиасов и неэкспортируемых имён. Помощников имени типа — три | Один обходчик с явными опциями и одно каноническое имя типа «путь.Имя» | R43–R46, R70, R71, R73 |
| S10 | В `noder/gone.hook.go` две ветки (пустой план и обычная) завершаются по-разному; `writeMaterializedFile` и `writeGeneratedPart` почти совпадают | Общий хвост `goneProcess` и один писатель | R97 |
| S11 | `go/types/gone_operator.go` (723 строки) и `types2/gone_operator.go` (477) поддерживаются вручную (бывший H7). На 154 сниппетах нашлось одно расхождение | Генерировать вариант `go/types` механизмом `generate_test.go` с явными исключениями; до этого — общий корпус сниппетов в тесте | R99 |

Мельче:
- `lazy.Of2` — отдельная реализация; выразить через `Of` над парой, тогда гонка R88 чинится в одном месте.
- gobex: имя типа вычисляется в нескольких местах (`type.go`, `decode.go`) — одна функция (R89).
- Фронтенд: обход объявлений типов повторён в `bitsUnderlying`, `underlyingBasic` и проверке целых; `packageNames`/`recvBase` повторяют `topLevelNames`/`methodKey`.

### Отложено: E8
`Ref[T].Load` → `T.EcsLoad` → `s.load` → `s.entityAt` возвращает сущность по значению через 4 уровня; `t.EcsLoad` в generic-е — косвенный вызов через словарь. Замер 2026-12-08 (`0cb8b881ab` против `7ffbf831d9`): `MoverRefs` 309 → 430 µs, `MoverStaleRefs` 77 → 123 µs; после `1f3f925380` refs ~407 µs. У наследников `entityAt` собирается по полям (`renderEntityAtFields`). Кэш storage в ссылку не возвращать.
Что сделать: `EcsLoad` сам проверяет `IsCurrent` и собирает сущность, `load` и `As<X>` — тонкие обёртки. Golden поменяется, замер — `ecs-bench.sh`. Делать после S4.

## Мёртвый код

**Рантайм `ecs`**
| Где | Что |
|---|---|
| `migration.go:153` | `IsRemovedStorage` |
| `task.go:18` | интерфейс `TaskI`; там же `Task.Reads`, `Task.Blocks` |
| `package.go:27` | `EntitiesByName` нигде не заполняется, чтение на `:51` всегда пусто; `Signature` |
| `desc.go:27` | `KindFeature` |
| `schema.go`, запросы, `BaseStorage` | `Schema.Removed`, `Query.IsNil`, `BaseStorage.Lock` и его `mu` |
| `src/ecs/net` | пакет никто не импортирует; в `server.go` есть недочёты [код]. Удаление — решение за пользователем |
| `storage.go` | недостижимы [код]: цикл в `finishRestore` (`:434–446`), повторная проверка (`:384`), клонирование (`:575`); `task.go:38–41` — ветка «legacy encoding» |

Только из тестов: `FindTypeIdByName`, `ReadGrid` (бывший A11: удалить Grid или переписать поверх `ComponentStorage.Block` — решение за пользователем), `MakeIdWorld`, `SavedWorldIds`, `Schema.Changed`, `Schema.Reconcile`, `Schema.Save`/`LoadSchema`.

Не мёртвый: `RunQueryRegistrations`. В репозитории её никто не вызывает, но программа обязана: без неё `QuerySeq` пуст.

**Библиотеки:** `lazy.NewAnyFn`, `New2Fn`, `New2AnyFn`; gobex `Decoder.DecodeType`, `Encoder.TypeById` вместе с картой `typeById`, `typeImportFunctions`; `rect2.EachRandomGrid` (пустая); пакеты `gamemath/intersect2` и `gamemath/mat22` (только строка `package`).

**Генератор ECS:** `componentMeta.typeName` (`generator.go:86`); `schemaState.versions` и `hashes` (`schema.go:42–43`, только запись); результат `bool` у `renderQuery`; ветки `entityField.pointer`/`component`; `metaWorldEntity.StoragePkg`/`StorageName`; запасной путь `foreignHas` с `runtimeRefRe` и `qualifiedNames` (`remap_ids.go:866–921`) работает только в тестах. `metaField.Flags` не удалять: он нужен S1.

**Фронтенд:** `Generated`, `Add`, `AppendTo` (`emit.go:16–32`); `firstSpecPos` (`gone.go:453`); `FileImport.LocalName` и `Decl` (`fileimports.go:23`); `syntax.NewImportDecl` и `NewPointerType` (`syntax/gone.go:249, 347`); `Warner`, `Warnf` и `goneSink.Warnf` (`gone.go:33–42`, никто не предупреждает — либо удалить, либо использовать для R72); `gone.Outer` (`locals.go:77`); `Enabled()` (`gone.go:18`); недостижимые ветки `goneCheckTypes` (`gone.hook.go:427–438`); параметр `resultTypes` в `lazy.go:340`. Только из тестов: `Generators`, `ResolveOutputs`, `DumpGenerated`, `Spec.IsGone`.

Открытые TODO по дизайну (оставить): `ref.go:188` (Defer → Dispose?), `world.go:66` (AddSystem).
