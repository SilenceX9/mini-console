# mini-console

A dashboard for an always-on Apple Silicon Mac: is everything running, what is using the machine right now, and tell me when something breaks.

[中文说明](README.zh.md)

- **Live chip view**: per-core CPU, GPU, Neural Engine, memory, temperature and power, read directly from the system. No root needed.
- **24-hour timeline**: drag back to any moment and the whole page shows what the machine was doing, who was using it, and what was down.
- **Services**: HTTP, TCP and launchd checks, history bars, logs, and one-click restart.
- **Docker containers**: finds containers in OrbStack, Docker Desktop, Colima or Podman; status, logs, usage and restart.
- **Energy**: kWh per day and what it costs.
- **Who is using it**: CPU, GPU and memory grouped by service, not by process.
- **Alerts**: ntfy, Telegram, webhook or Feishu. Alerts are queued on disk, so a network outage or restart does not lose them.
- **Other devices**: add another Mac, a Windows PC, or a Linux box / NAS with one command.
- **Home Assistant**: MQTT discovery, plus `/metrics` for Prometheus.
- **Local models**: try Ollama, mlx-vlm or any OpenAI-compatible server from the browser.

One binary, no dependencies, no telemetry.

> The interface is currently Chinese only. An English version is planned.

## Install

Requires an Apple Silicon Mac, Go 1.22+ and the Xcode command line tools.

```bash
go build -ldflags="-s -w" -o mini-console . && ./mini-console install
```

This copies the program to `~/.mini-console`, starts it at login, and prints the address and a generated password. `mini-console password` prints the password again; `mini-console uninstall` stops it and keeps your data.

To try it without installing, run `./mini-console`.

## Add your services

Either let the service report itself (see the 接入 page in the app for ready-made snippets):

```bash
~/.mini-console/bin/report run backup --name Backup --every 86400 -- ./backup.sh
```

or list it in `~/.mini-console/data/config.json` and restart. See [config.example.json](config.example.json).

| `check` | Passes when |
|---|---|
| `http` | the URL answers with `expect` (default: any status below 500) |
| `tcp` | the port accepts a connection |
| `launchd` | the agent named by `label` is running |
| `job` | the last run of the scheduled agent named by `label` exited with 0 |

With a `label`, the console can also show logs, attribute load, and restart the service.

Docker containers need no setup. To turn them off, set `"docker": { "off": true }`; to hide a few, use `"hide": ["name"]`.

## Home Assistant

See [docs/home-assistant.md](docs/home-assistant.md).

## Security

- Login is a password with a 90-day session. Repeated failures lock the address out for increasing periods.
- Traffic is plain HTTP. Use it on a trusted LAN or over Tailscale / WireGuard, or put it behind an HTTPS reverse proxy. Do not expose it to the internet directly.
- Reporting devices only send data. They never receive commands, and each has its own token.
- If Docker is installed, its socket is used only to list containers, read logs and usage, and restart them.
- The read-only token works for `/metrics` and `/api/v1/state` only.
- Behind a reverse proxy, all visitors share the proxy's address for login limiting.

## Known limits

- macOS asks for "Local Network" permission per binary. Checks against other machines, including an MQTT broker, may fail with "no route" until you allow it on the Mac's screen, and again after an upgrade.
- Sensor names vary by chip. Readings that are unavailable show as "—". Developed on M5 and M6.
- Energy is whole-machine power from the built-in sensors. It excludes displays and external devices, and has not been checked against a meter.
- Containers have only been tested with OrbStack.
- The console itself runs on macOS only.

## License

[MIT](LICENSE)
