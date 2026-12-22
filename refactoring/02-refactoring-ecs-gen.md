# Рефакторинг: рантайм `src/ecs`, генераторы и фронтенд компилятора

Снимок: после D107, 2026-12-22. S1, S5 (D104), S10, S11 и E8 (D105) сделаны, мёртвый код удалён (D106).

## Осталось
- **`ReadGrid`** вызывается только из тестов (сами `ecs.Grid` и `GridRegion` использует mengine): удалить или переписать поверх `ComponentStorage.Block` — решение за пользователем.
- **`src/ecs/net`** никто не импортирует; в `server.go` есть недочёты [код]. Удаление — решение за пользователем.
- Только из тестов, но это описанное API: `MakeIdWorld`, `SavedWorldIds`, `Schema.Changed`, `Schema.Reconcile`, `Schema.Save`/`LoadSchema`.
- Файлы компилятора (`dump.go`, `meta.go`) пишутся своими функциями с переименованием, а не общей с драйвером: модули разные.

Не мёртвое: `RunQueryRegistrations` — её вызывает программа, без неё `QuerySeq` пуст. `Query.IsNil`, `KindFeature`, `FindTypeIdByName`, `gobex.Decoder.DecodeType` использует mengine.

Открытые TODO по дизайну: `ref.go` (Defer → Dispose?), `world.go` (AddSystem).
