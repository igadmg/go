# Документация GONE

| Файл | О чём |
|---|---|
| [`00.architecture.md`](00.architecture.md) | слои, конвейер, инварианты, границы форка |
| [`01.language.md`](01.language.md) | синтаксис и семантика GONE-конструкций |
| [`02.generator.md`](02.generator.md) | встроенные генераторы: режимы, API, флаги компилятора, диагностика |
| [`03.upstream-sync.md`](03.upstream-sync.md) | runbook переезда на новый Go |
| [`04.decisions.md`](04.decisions.md) | принятые и открытые решения |
| [`05.verification.md`](05.verification.md) | проверка генерации: дампы, golden, состав `test.sh` |
| [`06.roadmap.md`](06.roadmap.md) | этапы коротко, открытые задачи, единственный бэклог |
| [`07.performance.md`](07.performance.md) | производительность ECS: методика, замеры, `Enum` и `Each` |
| [`09.id-layout.md`](09.id-layout.md) | раскладка `ecs.Id`: флаги, тип, индекс, диапазоны |
| [`10.operators.md`](10.operators.md) | перегрузка операторов `//gone:operator` (D33) |
| [`11.inheritance.md`](11.inheritance.md) | наследование сущностей и компонентов, `virtual`/`abstract` (D35) |
| [`12.defects.md`](12.defects.md) | модель памяти, допущения и известные ограничения рантайма |
| [`13.save-format.md`](13.save-format.md) | сейвы ECS: формат, схема, DTO, pack, миграции |
| [`14.external-generators.md`](14.external-generators.md) | внешние генераторы gog/net и драйвер `gone`: материализация, протокол |
| [`15.editor.md`](15.editor.md) | редактор: gonepls, манифест `.gone/overlay.json` (`GONE_OVERLAY`), расширение VS Code |
| [`16.install.md`](16.install.md) | установка: `install.sh`/`install.ps1`, архивы и пакеты msi/pkg/deb/rpm, `gonedist` |
| [`17.gonepls.md`](17.gonepls.md) | сборка gonepls: подмодуль `tools`, `install-gonepls.sh`, кросс-сборка, неполадки |
| [`18.refactoring-log.md`](18.refactoring-log.md) | лог рефакторинга: что сделано, что оставлено |
| [`19.scheduling.md`](19.scheduling.md) | планировщик тасков: граф по чтению и записи, ресурсы, команды, обработчики, деление обхода; рендер по снимку |
| [`20.known-defects-2026-12-29.md`](20.known-defects-2026-12-29.md) | обзор D129–D151: дефекты исправлены, остались пробелы в тестах |

Смежное:

- [`../README.md`](../README.md) — сборка и раскладка;
- [`../hooks.manifest`](../hooks.manifest) — единственный разрешённый дифф
  с upstream;
- [`../upstream.lock`](../upstream.lock) — базовая версия.
