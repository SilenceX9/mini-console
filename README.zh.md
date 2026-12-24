# mini-console

我的 Mac mini 上跑着二十来个服务。它突然变慢的时候，我总要 SSH 上去开 `top`，对着一堆进程名猜是谁干的；有服务半夜挂了，早上还得翻日志对时间。

所以我写了 mini-console：打开一个网页，就能看到它在忙什么、谁在占资源、哪个服务断了，然后当场重启。

[在线演示](https://silencex9.github.io/mini-console/zh/)（不用安装） · [English](README.md)

![看负载，拖回故障时刻，重启服务（演示数据）](docs/img/demo-zh.webp)

## 最值得一试的三点

- **知道是谁在占资源**：CPU、GPU 和内存沿进程树归到具体的 launchd 服务，不用再对着进程名猜。
- **能回到出事的那一刻**：拖动 24 小时时间轴，负载、占用排行和服务状态一起倒回去。
- **每个服务都能有合身的页面**：五种功能页写几行配置就有；想要别的，把「接入」页的说明交给你的 agent，它会用现成组件拼一页。

## 它是怎么变成现在这样的

一开始它只是我用来替掉 Gatus 的状态页，后来发现靠 `top` 取的负载又慢又不准，就改成直接读内核计数器、IOReport、SMC 和 HID。芯片图推翻了三版才定下来，最后加上时间轴，才算能回答「昨晚到底发生了什么」。

## 它能做什么

- **实时芯片图**：按本机的核心数生成，每个核心、GPU、神经引擎随真实负载点亮，不需要 root。
- **硬件历史和用电**：功耗、温度、网络、磁盘，从实时到 90 天；每天多少度电、大约多少钱。
- **健康检查**：HTTP、TCP、launchd、定时任务和 Docker 容器，带可用率、延迟和 7 天热力图。
- **日志和重启**：在网页上搜日志、重启服务，并确认它真的恢复了。
- **告警**：发到 ntfy、Telegram、Webhook 或飞书；断网时先存着，恢复后补发。可以按服务静音。
- **多设备**：Mac、Windows、Linux、NAS 各跑一个轻量 agent，只上报、不接受命令。
- **集成**：Prometheus `/metrics`、Home Assistant MQTT Discovery、供脚本上报的 HTTP API。

### 现成的功能页

主功能在正中，运行状态、日志和重启在旁边。[配置写法](docs/custom-pages.md)

| 页面 | 接什么 | 能做什么 |
|---|---|---|
| **流量统计** | mihomo / Clash | 按设备、订阅和网站看 14 天流量去了哪 |
| **订阅用量** | 代理订阅链接 | 剩余流量、到期日、节点延迟，直接换链接 |
| **摄像头** | go2rtc | 单路或全部一起看、截图、增删；点了才拉流 |
| **接口查询** | 返回 JSON 的搜索接口 | 配好字段就是一个搜索页，密钥不进浏览器 |
| **本地模型** | Ollama、mlx-vlm、兼容 OpenAI 的服务 | 发文字和图片试用；mlx-vlm 闲置后可自动休眠 |

![流量统计页（演示数据）](docs/img/traffic-zh.webp)

mlx-vlm 休眠实测：一个 4B 4-bit 模型从 3.4 GB 降到约 94 MB，下一个请求约 2.5 秒唤醒。

组件和模板都不够用时，可以[自己写一个完整的页面](docs/custom-pages.md#3-write-a-page)，要从源码编译。

## 一些小巧思

- **像素办公室**：服务列表可以切成一间办公室，每个服务是一名员工，出问题的一眼就能看到。
- **少打扰**：连续两次失败才告警，同时发生的合成一条；你手动停掉的容器不算故障。
- **机器断电也能知道**：可以定时访问一个外部心跳地址，Mac 失联时由对方通知你。
- **换机器不用重来**：设置、令牌和历史打包成一个文件，在新机器上传就恢复。
- **网址就是状态**：视图、设备和时间范围都在 URL 里，收藏或刷新后还是同一个画面。
- **⌘K**：在任何页面都能搜服务、跳转。

## 性能开销

监控工具自己不该成为负载，所以没人看的时候它会降频：采样从每秒一次降到 5 秒一次。

| 在我的 M6 Mac mini 上，监控 23 项服务 | CPU（占单个核心） | 内存 |
|---|---|---|
| 没人看 | 约 0.3% | 约 35 MB |
| 开着首页，每秒采样 | 约 1.4% | 约 42 MB |

这是主进程 25 秒内的实测，不含它偶尔调用的 `ps` 和 `top`。二进制约 11 MB，没有第三方 Go 包，没有数据库，前端是原生 JS。没有遥测。

## 和其他工具比

| | 它更适合 | mini-console 多了什么 |
|---|---|---|
| **Uptime Kuma** | 从任何机器检查网站和端口，通知渠道多得多 | 这台 Mac 在忙什么、是哪个服务在占用，还能重启它 |
| **Beszel** | 很多台 Linux 服务器 | 每个核心、GPU、神经引擎、功耗、launchd |
| **Grafana + Prometheus** | 大量服务器、自定义图表 | 装完就能用；想两个都用，它也有 `/metrics` |

## 适配

| | 支持 | 说明 |
|---|---|---|
| **控制台装在哪** | Apple 芯片的 Mac，macOS 13 以上 | 在 M4 和 M6 上实测；其他芯片读不到的数值显示「—」。不支持 Intel Mac |
| **用什么看** | 电脑和手机的浏览器 | 界面有中文和英文，[加一种语言](docs/translating.md)只要一个 JSON 文件 |
| **能接入的其他设备** | Apple 芯片的 Mac、Windows、Linux、NAS | 各一条命令。Windows 读不到 CPU 温度；AMD 显卡没测过 |
| **服务** | HTTP、TCP、launchd、定时任务 | 自己的脚本也能主动上报 |
| **容器** | OrbStack、Docker Desktop、Colima、Podman | 自动发现；只在 OrbStack 上实测过 |
| **本地模型** | Ollama、mlx-vlm、兼容 OpenAI 的服务 | 在网页上直接试用；Ollama 没有实测过 |
| **摄像头** | go2rtc | H.264 和 H.265，能不能放 H.265 看浏览器 |
| **代理** | mihomo / Clash 接口 | 内置的流量采集只用模拟数据测过 |
| **智能家居和监控** | Home Assistant（MQTT）、Prometheus | 检查 HA 是否在线，已在真实的 HA 上使用；把 Mac 的数据经 MQTT 发进 HA（[接入说明](docs/home-assistant.md)）还没在真实的 HA 上测过 |

## 安装

1. 在要当服务器的 Mac 上打开「终端」，运行：

   ```bash
   curl -fsSL https://github.com/SilenceX9/mini-console/releases/latest/download/install.sh | sh
   ```

2. 打开它显示的地址，用显示的密码登录。
3. 手机或别的电脑：把地址里的 `127.0.0.1` 换成这台 Mac 的局域网 IP。

脚本会核对下载的文件，装到 `~/.mini-console`，登录后自动启动。端口 8780 被占用时，把命令结尾的 `sh` 换成 `CONSOLE_LISTEN=:8781 sh`。

| 要做什么 | 命令 |
|---|---|
| 升级 | 再跑一次安装命令，数据和设置保留 |
| 再看一次密码 | `~/.mini-console/bin/mini-console password` |
| 卸载 | `~/.mini-console/bin/mini-console uninstall`，数据保留 |

<details><summary>自己编译</summary>

需要 Go 1.22 以上和 Xcode 命令行工具。

```bash
go build -ldflags="-s -w" -o mini-console ./app && ./mini-console install
```

只想试试：直接运行 `./mini-console`。

</details>

## 添加服务

让服务自己上报（页面「接入」里有现成命令）：

```bash
~/.mini-console/bin/report run backup --name 每日备份 --every 86400 -- ./backup.sh
```

或写进 `~/.mini-console/data/config.json` 后重启控制台，写法见 [config.example.json](config.example.json)。`check` 可选 `http`、`tcp`、`launchd`（进程在跑）、`job`（定时任务上次退出码为 0）。填了 `label` 才能看日志、统计负载和重启。

本地模型也写在这个文件里。mlx-vlm 不会自己卸载模型，加上 `idle_minutes` 就能在闲置后释放内存（默认关闭）：

```json
"local_model": { "type": "mlx", "url": "http://127.0.0.1:8000", "label": "com.example.mlx-vlm", "idle_minutes": 30 }
```

它靠重启 `label` 对应的 launchd 服务来释放，所以启动命令里不要写 `--model`，让模型在第一个请求时再加载。如果有别的程序定时向模型发请求，它就一直不算闲置。

Docker 容器不用配置。不想看到就写 `"docker": { "off": true }`，只藏几个用 `"hide": ["名字"]`。

## 安全

- 密码登录，90 天有效；连续输错会越等越久。设置页能改密码、退出别的浏览器、重置令牌。
- 备份文件里有令牌和订阅链接，没有登录密码。下载和恢复都要再输一次密码，文件请自己收好。
- 走的是 HTTP。请在可信局域网或 Tailscale / WireGuard 里用，或放在 HTTPS 反向代理后面，不要直接暴露到公网。
- 设备只上报数据，不接受命令，每台一个令牌。
- 装了 Docker 时会访问它的套接字，只用来列容器、读日志和占用、重启。
- 只读令牌只能读 `/metrics` 和 `/api/v1/state`。

## 已知限制

- 芯片读数用的是苹果没有公开的接口，系统大版本更新后有可能读不到。
- macOS 的「本地网络」权限按程序授权。检查别的机器或连 MQTT 服务器时可能要先在这台 Mac 的屏幕上点允许，升级后要再点一次。
- 用电是芯片传感器报的整机功耗，不含显示器和外接设备，没有和电表核对过。

## 许可证

[MIT](LICENSE)

## 致谢

感谢 [Linux Do 社区](https://linux.do/)。
