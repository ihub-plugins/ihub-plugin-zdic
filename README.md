# ihub-plugin-zdic

Standalone pure-Go external plugin for **Zdic (汉典字典)** — Chinese character and word pronunciation (pinyin / zhuyin), radicals, stroke counts, definitions, and English glosses from [zdic.net](https://zdic.net).

Pure standard library, zero external dependencies, no CGO, no model calls.

## Endpoints

- `GET /api/zdic?q=<word>&traditional=<bool>` — returns `{"ok":true,"result":{word, found, url, title, pinyin, zhuyin, meta, definitions, english, source}}`. Missing entries return `found: false` (HTTP 200); lookup/network failures return HTTP 400 with localized `error` and `hint`.
- `GET /api/settings` — returns `{"ok":true,"settings":{"ui_language":...}}`.
- `GET /api/zdic/assets/{name}` — serves files from `panel/` under `IHUB_PLUGIN_DIR` (default `.`) with the matching MIME type.
- `GET /health` — health check (provided by `kit`).

## Build & Test

```bash
make vet
make test
make build          # outputs dist/zdic/
# make install      # installs dist/zdic via $(IHUB_BIN) plugin install --force
```

## Layout

```text
manifest.json      external plugin manifest (command ./zdic, transport auto, panel panel)
main.go            HTTP routes & static assets
zdic.go            zdic.net fetcher and RE2-safe HTML parser
i18n.go            embedded locale catalog lookup
kit/kit.go         transport/auth/lifecycle kit
locales/           en / zh-CN translations
panel/index.html   self-contained lookup panel
```
