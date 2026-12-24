# Custom service pages

There are three ways to get a page that fits your service. Start with the first: the first two need no code.

## 1. Report what matters

Every connected service gets a page at `/s/<id>`, built from shared components. Each one appears only when there is data for it.

| Component | Report this |
|---|---|
| Status, uptime, recent checks, 7-day heatmap, failures | `status`, `message`, `every` |
| CPU, GPU and memory charts | `label` or `pid` (or `cpu`, `gpu`, `mem`) |
| Metric cards, with a trend for numbers | `metrics`, up to 12 |
| Progress bar and "running since" | `progress`, `running` |
| Duration of each run | `took` |
| Buttons that call your service | `actions`, up to 4, on this Mac only |
| Logs and restart | `label` of a launchd agent |

On the Connect page, copy the AI instructions, paste them into your agent, and say what the service does and what you want to see.

## 2. Use a template

Add one block to a service in `config.json` and restart the console. The main function takes the middle of the page, and status, uptime, logs and restart sit beside it. You can leave out `check`: the console then checks the API the page depends on. There can be one `cameras`, one `subscriptions` and one `traffic` service, and any number of `query` ones. A service takes one block only.

### Search: type something, call an API, list the results

For any service with an HTTP API that returns JSON. Add `query` to the service in `config.json` and restart the console:

```json
{ "id": "searxng", "name": "SearXNG", "check": "http", "target": "http://127.0.0.1:8080/", "port": 8080,
  "query": {
    "url": "http://127.0.0.1:8080/search?format=json&q={q}",
    "list": "results", "title": "title", "link": "url", "detail": "content", "time": "publishedDate", "group": "engine"
  } }
```

| Field | Meaning |
|---|---|
| `url` | The API address. `{q}` becomes the typed text |
| `body` | A JSON body. If set, the request is a POST. `{q}` works here too |
| `headers` | Extra request headers, such as a token |
| `list` | Where the results are, as a path like `data.items`. `*` means every entry |
| `title` | Field for the title (required) |
| `link`, `detail`, `time` | Fields for the link, the small text and the date |
| `code` | Field for an access code, copied along with the link |
| `group` | Field to filter by. `@key` uses the name matched by `*` in `list` |
| `labels` | Display names for groups, such as `{"gh": "GitHub"}` |
| `hint` | Placeholder of the search box |

The console calls the API, so it can stay on 127.0.0.1 and the headers never reach the browser. Only `http`, `https` and `magnet` links can be clicked.

### Cameras: watch go2rtc streams

```json
{ "id": "cameras", "name": "Cameras",
  "cameras": { "url": "http://127.0.0.1:1984", "rtsp": "rtsp://192.168.1.20:8554", "viewers": { "192.168.1.30": "Living room TV" } } }
```

| Field | Meaning |
|---|---|
| `url` | The go2rtc API address (required) |
| `rtsp` | Start of the address to give to other players. Leave it out to hide playback URLs |
| `viewers` | Names for the devices that are watching, by IP |

A stream called `<name>_sub` is treated as the low-bitrate version of `<name>` and used when all cameras play together. The console only forwards known paths and configured stream names, because go2rtc's own API can run commands. Snapshots use the `ffmpeg` at `~/.mini-console/bin/ffmpeg` (or the path in `FFMPEG`), and fall back to go2rtc's own snapshots without it.

### Subscriptions: data left and expiry

```json
{ "id": "plans", "name": "Subscriptions", "subscriptions": { "clash": "http://127.0.0.1:9090", "secret": "" } }
```

Add the links on the page itself. Usage comes from the `subscription-userinfo` header that most providers send, and is refreshed every 30 minutes. `clash` is optional: with it, the page also lists nodes and latency from the provider of the same name.

### Traffic: where it went

```json
{ "id": "traffic", "name": "Traffic", "traffic": { "clash": "http://127.0.0.1:9090", "secret": "", "devices": { "192.168.1.30": "TV", "192.168.1.31": "iPhone" } } }
```

The console reads `/connections` every 5 seconds and keeps 90 days. Connections that open and close between two reads are missed, so totals run slightly low. `devices` names source IPs. Use the same name for several IPs to count them as one device, or end an address with `*`.

### Local model

Set `local_model` at the top level of `config.json`. See the README.

## 3. Write a page

For a fully custom page (a queue, a camera wall, a login flow), build from source and add one file. Files marked `private` replace the empty hooks in `app/ext_none.go`, so you never edit the core. Copy `app/ext_none.go` to `app/ext_mine.go`, change its first line to `//go:build private`, and fill in the hooks you need.

This adds a service with its own page at `/queue`:

```go
import (
	"errors"
	"html/template"
	"net/http"
	"time"
)

func init() {
	items = append(items, Item{ID: "queue", Name: "Queue", Group: "任务", Kind: "http",
		Target: "http://127.0.0.1:9000/health", Page: "/queue", Every: time.Minute})
	ownTabs["/queue"] = navLink{Tab: "queue", Icon: "zap", Name: "Queue"}
	template.Must(page.Parse(`{{define "queue"}}{{template "head" .}}
<div class="hero"><h1>Queue</h1><p>What is waiting</p></div>
<section class="card"><div class="metrics" id="q"></div></section>
<script>
addEventListener('DOMContentLoaded', function(){ // window.mc loads after inline scripts
mc.getJSON('/api/queue').then(function(j){
  document.querySelector('#q').innerHTML = j.map(function(m){
    return '<div><span>' + mc.h(m.name) + '</span><b>' + mc.h(m.value) + '</b></div>'}).join('')
})
})
</script>{{template "foot"}}{{end}}`))
}

func privRegister(mux *http.ServeMux) {
	mux.HandleFunc("/queue", func(w http.ResponseWriter, r *http.Request) { render(w, "queue", view{Tab: "queue"}) })
	mux.HandleFunc("/api/queue", func(w http.ResponseWriter, r *http.Request) {
		jsonOut(w, []map[string]string{{"name": "Waiting", "value": "3"}, {"name": "Speed", "value": "41 fps"}})
	})
}
```

Then build with the tag and install:

```bash
go build -tags private -ldflags="-s -w" -o mini-console ./app && ./mini-console install
```

What you can reuse:

- **Templates**: `head`, `foot`, and `hero` for the title.
- **Styles**: `card`, `metrics`, `stat`, `chart`, `banner`, `events`, `pill`, `btn` in `app/web/app.css`. `app/web/svc.js` shows them in use.
- **Scripts**: `window.mc` has `getJSON`, `post`, `h` (escape HTML), `ask` (confirm), `note` (toast), `mspark` (sparkline). `mcPlot` draws the charts.

Groups use their Chinese names in the source: 网络 (network), AI, 影视 (media), 设备 (devices), 容器 (containers), 任务 (jobs).

Pages and APIs added this way are behind the console's login. Always escape text with `mc.h`, and never pass user input to a shell.
