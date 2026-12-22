# Рефакторинг: рантайм `src/ecs`, генераторы и фронтенд компилятора

Снимок: после D108, 2026-12-22. S1, S5 (D104), S10, S11 и E8 (D105) сделаны, мёртвый код удалён (D106).

## Осталось
- **`src/ecs/net`** остаётся (D107), но это заготовка: порт `:1234` зашит, `Listen` и `Register` не возвращают ошибок, остановка ждёт, пока клиенты отключатся сами, цикл `Accept` при постоянной ошибке крутится без паузы.
- Только из тестов, но это описанное API: `MakeIdWorld`, `SavedWorldIds`, `Schema.Changed`, `Schema.Reconcile`, `Schema.Save`/`LoadSchema`.
- Файлы компилятора (`dump.go`, `meta.go`) пишутся своими функциями с переименованием, а не общей с драйвером: модули разные.

Не мёртвое: `ReadGrid` — API к `ecs.Grid` (D107). `RunQueryRegistrations` — её вызывает программа, без неё `QuerySeq` пуст. `Query.IsNil`, `KindFeature`, `FindTypeIdByName`, `gobex.Decoder.DecodeType` использует mengine.

Открытые TODO по дизайну: `ref.go` (Defer → Dispose?), `world.go` (AddSystem).
