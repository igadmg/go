# Patch snapshots

`git format-patch` снимки локальных коммитов `gone` относительно
`upstream/<branch>`, по одному файлу на коммит.

Они нужны для трёх вещей:

- ревью диффа целиком, без git-истории;
- переноса языка на другой форк/ветку;
- быстрой проверки, что после rebase не потерялся ни один hunk.

Источник правды — git-ветка `gone`. Снимки обновляются скриптом:

```sh
gone/scripts/sync-upstream.sh --snapshot
```

или вручную:

```sh
git format-patch upstream/release-branch.go1.27..gone -o gone/patches/
```

Не редактируй патчи руками: следующий снимок их перезапишет.
