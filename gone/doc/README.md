# Документация GONE

| Файл | О чём |
|---|---|
| [`00.architecture.md`](00.architecture.md) | слои, конвейер, инварианты, границы форка |
| [`01.language.md`](01.language.md) | синтаксис и семантика GONE-конструкций |
| [`02.generator.md`](02.generator.md) | annotation/syntax режимы, Plan, Oracle, эмиссия |
| [`03.upstream-sync.md`](03.upstream-sync.md) | runbook переезда на новый Go |
| [`04.decisions.md`](04.decisions.md) | принятые и открытые решения |
| [`05.verification.md`](05.verification.md) | дампы, golden, независимая проверка |
| [`06.roadmap.md`](06.roadmap.md) | M0–M5, критерии готовности |
| [`07.ecs-plan.md`](07.ecs-plan.md) | ECS-first план, слайсы и бэклог |
| [`08.extensions.md`](08.extensions.md) | кодоген как внешняя библиотека: словарь, ABI, драйвер |
| [`09.id-layout.md`](09.id-layout.md) | раскладка `ecs.Id`: флаги, тип, индекс, диапазоны |
| [`10.operators.md`](10.operators.md) | перегрузка операторов `//gone:operator` (D33) |
| [`11.inheritance.md`](11.inheritance.md) | наследование сущностей и компонентов, `virtual`/`abstract` (D35) |
| [`12.defects.md`](12.defects.md) | известные, ещё не исправленные дефекты |
| [`13.save-format.md`](13.save-format.md) | формат сейва ECS: заголовок, storage-секции, Id, загрузка, версии |
| [`14.external-generators.md`](14.external-generators.md) | внешние annotation-генераторы и драйвер `gone`: материализация, gog/net, протокол |

Смежное:

- [`../README.md`](../README.md) — сборка и раскладка;
- [`../hooks.manifest`](../hooks.manifest) — единственный разрешённый дифф
  с upstream;
- [`../upstream.lock`](../upstream.lock) — базовая версия.
