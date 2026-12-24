# Translating

You do not need to know Chinese or Go.

1. Create `app/web/i18n/<code>.json`, for example `de.json` or `pt-BR.json`.
2. Add `"_name"`, the language's own name, and translate the values of `app/web/i18n/en.json`. **Your keys are the English texts:**

```json
{
 "_name": "Deutsch",
 "Settings": "Einstellungen",
 "{0} outage, {1} || {0} outages, {1}": "{0} Ausfall, {1} || {0} Ausfälle, {1}"
}
```

- `{0}`, `{1}` are filled in by the program. Keep all of them; the order can change.
- ` || ` separates the form used when the first value is 1 from the form used for everything else.
- Anything you leave out is shown in English, so a partial translation is welcome.
- The long text behind `/api/v1/help` is optional: copy `app/web/i18n/help.en.txt` to `help.<code>.txt`.

To list what is still missing:

```bash
go run ./app translate de
```

To check and try it:

```bash
go test -run I18n ./app && CONSOLE_LANG=de go run ./app
```

The app follows the Mac's language, and Settings has a language switch. Notifications and Home Assistant names use the same language.

Note for developers: the source strings are Chinese and `en.json` maps them to English. Wrap new text in `tr("…")` (Go), `{{t "…"}}` (templates) or `T('…')` (JavaScript) and add the English line. The test fails on any text that is not wrapped or has no English.
