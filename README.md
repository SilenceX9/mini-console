# mini-console

My Mac mini runs about twenty services. When it got slow, I would SSH in, open `top`, and guess from a list of process names. When something died overnight, I spent the morning lining up timestamps across logs.

So I wrote mini-console: one web page that shows what the machine is busy with, which service is using it, and what is down, with a restart button next to it.

[Live demo](https://silencex9.github.io/mini-console/) (nothing to install) · [中文说明](README.zh.md)

![Watching load, going back to an outage, restarting a service (sample data)](docs/img/demo-en.webp)

## Three things to try first

- **See who is using the machine**: CPU, GPU and memory are rolled up the process tree to the launchd service, so there is no guessing from process names.
- **Go back to when it broke**: drag the 24-hour timeline, and load, top usage and service status rewind together.
- **Give each service a page that fits**: five ready-made pages take a few lines of config. For anything else, paste the instructions from the Connect page into your agent, and it builds one from the shared components.

## How it got here

It started as a status page to replace Gatus, until I noticed that load numbers taken from `top` were slow and wrong, and switched to reading kernel counters, IOReport, SMC and HID directly. The chip view took four tries, and the timeline came last, which is when it could finally answer "what happened last night?"

## What it does

- **Live chip view**: laid out from this machine's own core counts. Each core, the GPU and the Neural Engine light up with real load. No root needed.
- **Hardware history and energy**: power, temperature, network and disk, from live to 90 days, plus kWh per day and roughly what it costs.
- **Health checks**: HTTP, TCP, launchd, scheduled jobs and Docker containers, with uptime, latency and a 7-day heatmap.
- **Logs and restart**: search logs and restart from the page. It then checks that the service really came back.
- **Alerts**: ntfy, Telegram, webhook or Feishu. They are saved while the network is down and sent once it returns. Any service can be muted on its own.
- **Multiple devices**: a lightweight agent for Macs, Windows, Linux and NAS. Agents only report, never accept commands.
- **Integrations**: Prometheus `/metrics`, Home Assistant MQTT discovery, and an HTTP API for your own scripts.

### Ready-made pages

The main function sits in the middle, with status, logs and restart beside it. [How to configure them](docs/custom-pages.md)

| Page | Works with | What you can do |
|---|---|---|
| **Traffic** | mihomo / Clash | See where 14 days of traffic went, by device, plan and site |
| **Subscriptions** | Proxy subscription links | Data left, expiry date, node latency, and replacing a link in place |
| **Cameras** | go2rtc | Watch one or all, take snapshots, add and remove. Streams start only when you click |
| **Search** | Any search API that returns JSON | Map the fields and get a search page. Keys never reach the browser |
| **Local models** | Ollama, mlx-vlm, OpenAI-compatible servers | Try them with text and images. mlx-vlm can go to sleep when idle |

![The traffic page (sample data)](docs/img/traffic-en.webp)

mlx-vlm sleep, measured: a 4B 4-bit model dropped from 3.4 GB to about 94 MB, and woke up in about 2.5 seconds on the next request.

When components and templates are not enough, you can [write your own page](docs/custom-pages.md#3-write-a-page), which needs a build from source.

## Small touches

- **Pixel office**: switch the service list to an office where every service is a person at a desk, and spot the one in trouble at a glance.
- **Fewer interruptions**: alerts need two failures in a row, problems that happen together arrive as one message, and a container you stopped yourself is not an outage.
- **Knows when the Mac itself is gone**: it can ping an external heartbeat URL, so the other side tells you if the machine loses power or network.
- **Moving to a new Mac**: settings, tokens and history go into one backup file. Upload it there to restore.
- **The URL is the state**: view, device and time range live in the address, so a bookmark or refresh brings back the same screen.
- **⌘K**: find a service or jump to it from any page.

## Overhead

A monitor should not become the load, so it slows down when nobody is watching: sampling drops from every second to every 5 seconds.

| On my M6 Mac mini, watching 23 services | CPU (of one core) | Memory |
|---|---|---|
| Nobody watching | about 0.3% | about 35 MB |
| Home page open, sampling every second | about 1.4% | about 42 MB |

Measured on the main process over 25 seconds, not counting the `ps` and `top` calls it makes now and then. The binary is about 11 MB, with no third-party Go packages, no database, and a vanilla JS frontend. No telemetry.

## Compared with other tools

| | Better at | What mini-console adds |
|---|---|---|
| **Uptime Kuma** | Checking sites and ports from any machine, with many more notification channels | What the Mac is doing, which service is using it, and restarting it |
| **Beszel** | Many Linux servers | Per-core load, GPU, Neural Engine, power, launchd |
| **Grafana + Prometheus** | Large fleets and custom charts | Works right after install, and has `/metrics` if you want both |

## Compatibility

| | Supported | Notes |
|---|---|---|
| **Runs on** | Apple Silicon Macs, macOS 13 or newer | Tested on M4 and M6. Readings another chip does not provide show as "—". No Intel Macs |
| **View from** | Any desktop or phone browser | English and Chinese. [Add your language](docs/translating.md) with one JSON file |
| **Other devices you can add** | Apple Silicon Macs, Windows, Linux, NAS | One command each. No CPU temperature on Windows; AMD GPUs are untested |
| **Services** | HTTP, TCP, launchd, scheduled jobs | Your own scripts can report in too |
| **Containers** | OrbStack, Docker Desktop, Colima, Podman | Found automatically. Only OrbStack has been tested |
| **Local models** | Ollama, mlx-vlm, OpenAI-compatible servers | Try them from the browser. Ollama is untested |
| **Cameras** | go2rtc | H.264 and H.265. H.265 playback depends on the browser |
| **Proxy** | mihomo / Clash API | The built-in traffic recorder has only been tested with simulated data |
| **Smart home and metrics** | Home Assistant (MQTT), Prometheus | Checking that Home Assistant is up is in daily use. Sending Mac data to it over MQTT ([setup](docs/home-assistant.md)) has not been tested with a real one yet |

## Install

1. Open Terminal on the Mac you use as a server and run:

   ```bash
   curl -fsSL https://github.com/SilenceX9/mini-console/releases/latest/download/install.sh | sh
   ```

2. Open the address it prints and sign in with the password it prints.
3. From a phone or another computer, replace `127.0.0.1` in the address with this Mac's LAN IP.

The script verifies the download, installs to `~/.mini-console`, and starts at login. If port 8780 is taken, change the final `sh` to `CONSOLE_LISTEN=:8781 sh`.

| To | Run |
|---|---|
| Upgrade | The install command again. Data and settings stay |
| Show the password | `~/.mini-console/bin/mini-console password` |
| Uninstall | `~/.mini-console/bin/mini-console uninstall`. Your data stays |

<details><summary>Build from source</summary>

Needs Go 1.22+ and the Xcode command line tools.

```bash
go build -ldflags="-s -w" -o mini-console ./app && ./mini-console install
```

To try it without installing, run `./mini-console`.

</details>

## Add your services

Either let the service report itself (the Connect page in the app has ready-made snippets):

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

Local models go in the same file. mlx-vlm does not unload a model by itself. Set `idle_minutes` to release its memory when idle (off by default):

```json
"local_model": { "type": "mlx", "url": "http://127.0.0.1:8000", "label": "com.example.mlx-vlm", "idle_minutes": 30 }
```

This restarts the launchd agent named by `label`, so leave `--model` out of its launch command and let the first request load the model. If something else sends requests on a schedule, the model never counts as idle.

Docker containers need no setup. To turn them off, set `"docker": { "off": true }`; to hide a few, use `"hide": ["name"]`.

## Security

- Login is a password with a 90-day session. Repeated failures lock the address out for increasing periods. In Settings you can change the password, sign out other browsers and reset tokens.
- A backup contains your tokens and subscription links, but not your password. Downloading and restoring both ask for the password again. Keep the file somewhere safe.
- Traffic is plain HTTP. Use it on a trusted LAN or over Tailscale / WireGuard, or put it behind an HTTPS reverse proxy. Do not expose it to the internet directly.
- Reporting devices only send data. They never receive commands, and each has its own token.
- If Docker is installed, its socket is used only to list containers, read logs and usage, and restart them.
- The read-only token works for `/metrics` and `/api/v1/state` only.
- Behind a reverse proxy, all visitors share the proxy's address for login limiting.

## Known limits

- Chip readings use private Apple interfaces and may stop working after a major macOS update.
- macOS asks for "Local Network" permission per binary. Checks against other machines, including an MQTT broker, may fail with "no route" until you allow it on the Mac's screen, and again after an upgrade.
- Energy is whole-machine power from the built-in sensors. It excludes displays and external devices, and has not been checked against a meter.

## License

[MIT](LICENSE)

## Thanks

Thanks to the [Linux Do community](https://linux.do/).
