# mini-console

给长期开机的 Apple 芯片 Mac 用的控制台：服务都在跑吗、现在谁在占用机器、出问题时通知我。

[English](README.md)

- **实时芯片图**：每个核心、GPU、神经引擎、内存、温度和功耗，直接读系统，不需要 root。
- **24 小时时间轴**：拖回任意一刻，整页显示当时的负载、谁在用、哪个服务断了。
- **服务**：HTTP、TCP、launchd 检查，历史条、日志、一键重启。
- **Docker 容器**：自动发现 OrbStack、Docker Desktop、Colima、Podman 里的容器，看状态、日志、占用，能重启。
- **用电**：每天用了几度、大约多少钱。
- **谁在用**：CPU、GPU、内存按服务归类，不是一堆进程名。
- **告警**：ntfy、Telegram、Webhook、飞书。先存盘再发，断网或重启都不会丢。
- **其他设备**：一条命令接入别的 Mac、Windows、Linux 或 NAS。
- **Home Assistant**：MQTT 自动发现；另有给 Prometheus 的 `/metrics`。
- **本地模型**：在网页上试用 Ollama、mlx-vlm 或任何兼容 OpenAI 的服务。

单个程序，无依赖，不收集数据。

## 安装

需要 Apple 芯片的 Mac、Go 1.22 以上和 Xcode 命令行工具。

```bash
go build -ldflags="-s -w" -o mini-console . && ./mini-console install
```

程序会装到 `~/.mini-console`，开机自启，并显示地址和自动生成的密码。`mini-console password` 再看一次密码；`mini-console uninstall` 停用，数据保留。

只想试试：直接运行 `./mini-console`。

## 添加服务

让服务自己上报（页面「接入」里有现成命令）：

```bash
~/.mini-console/bin/report run backup --name 每日备份 --every 86400 -- ./backup.sh
```

或写进 `~/.mini-console/data/config.json` 后重启，写法见 [config.example.json](config.example.json)。`check` 可选 `http`、`tcp`、`launchd`（进程在跑）、`job`（定时任务上次退出码为 0）。填了 `label` 才能看日志、统计负载和重启。

Docker 容器不用配置。不想看到就写 `"docker": { "off": true }`，只藏几个用 `"hide": ["名字"]`。

## Home Assistant

见 [docs/home-assistant.md](docs/home-assistant.md)。

## 安全

- 密码登录，90 天有效；连续输错会越等越久。
- 走的是 HTTP。请在可信局域网或 Tailscale / WireGuard 里用，或放在 HTTPS 反向代理后面，不要直接暴露到公网。
- 设备只上报数据，不接受命令，每台一个令牌。
- 装了 Docker 时会访问它的套接字，只用来列容器、读日志和占用、重启。
- 只读令牌只能读 `/metrics` 和 `/api/v1/state`。

## 已知限制

- macOS 的「本地网络」权限按程序授权。检查别的机器或连 MQTT 服务器时可能要先在这台 Mac 的屏幕上点允许，升级后要再点一次。
- 不同芯片的传感器不一样，读不到的显示「—」。在 M5 和 M6 上开发。
- 用电是芯片传感器报的整机功耗，不含显示器和外接设备，没有和电表核对过。
- 容器只在 OrbStack 上实测过。
- 控制台本身只能在 macOS 上运行。

## 许可证

[MIT](LICENSE)
