# Source layout

This is one Go package, so its files share one folder. The prefix says what a file is for.

| Prefix | What it does |
|---|---|
| (none) | Startup, config, install, backup, translations, hooks for private code |
| `hw_` | Reads the hardware and keeps its history. `hw_native.c` talks to macOS |
| `check_` | Health checks, Docker containers, events |
| `ui_` | Page templates, navigation, settings, static files |
| `page_` | Ready-made pages: cameras, subscriptions, traffic, search, local models |
| `link_` | Everything that connects from or to outside: reports, devices, alerts, metrics, Home Assistant |
| `auth_` | Sign-in, sessions, password |

| Folder | What is in it |
|---|---|
| `web/` | Scripts, styles, images and translations, built into the binary |
| `agents/` | Reporters for Linux, NAS and Windows |
| `demo/` | Browser side of the live demo |
