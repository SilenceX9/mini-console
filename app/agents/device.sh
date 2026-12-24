#!/bin/sh
# 把这台 Linux 机器 / NAS 的负载报给 mini-console。只读 /proc 和 /sys，不需要 root，不接受任何下发命令。
#   CONSOLE_URL=http://… CONSOLE_TOKEN=… sh mini-device <id> [--name 名称] [--every 3] [--types PPPPEEEE] [--alert] [install]
#   sh mini-device uninstall
# install：存到 ~/.mini-device，后台运行，开机自启用 crontab @reboot；用不了 crontab 的（有的 NAS）改用 systemd 用户服务。--alert：断开时控制台告警。
export LC_ALL=C
dir="$HOME/.mini-device"; unit="$HOME/.config/systemd/user/mini-device.service"
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
stop() { [ -f "$unit" ] && systemctl --user disable --now mini-device 2>/dev/null; [ -f "$dir/pid" ] && kill "$(cat "$dir/pid")" 2>/dev/null; rm -f "$dir/pid"; }
stopbg() { sleep 1; [ -f "$dir/pid" ] && kill "$(cat "$dir/pid")" 2>/dev/null; rm -f "$dir/pid"; }
if [ "$1" = uninstall ]; then
  stop; crontab -l 2>/dev/null | grep -v '\.mini-device/run' | crontab - 2>/dev/null; rm -f "$unit"; rm -rf "$dir"; echo "已停止并取消开机自启"; exit 0
fi
id=$1; [ -n "$id" ] && shift
name=; every=3; types=; alert=0; inst=0
while [ $# -gt 0 ]; do
  case $1 in
    --name) name=$2; shift 2 ;; --every) every=$2; shift 2 ;; --types) types=$2; shift 2 ;;
    --alert) alert=1; shift ;; install) inst=1; shift ;; *) echo "不认识的参数 $1" >&2; exit 64 ;;
  esac
done
case $id in ''|*[!a-z0-9_-]*) sed -n 2,5p "$0"; exit 64 ;; esac
case $every in ''|*[!0-9]*|0) echo "--every 要是正整数" >&2; exit 64 ;; esac
[ -n "$CONSOLE_URL" ] && [ -n "$CONSOLE_TOKEN" ] || { echo "先设 CONSOLE_URL 和 CONSOLE_TOKEN" >&2; exit 64; }
command -v curl >/dev/null || { echo "需要 curl" >&2; exit 69; }

if [ $inst = 1 ]; then
  stop; mkdir -p "$dir" && chmod 700 "$dir" && cp "$0" "$dir/device.sh" || exit 1
  q() { printf "'%s'" "$(printf %s "$1" | sed "s/'/'\\\\''/g")"; }
  a="$id --every $every"; [ -n "$name" ] && a="$a --name $(q "$name")"; [ -n "$types" ] && a="$a --types $(q "$types")"; [ $alert = 1 ] && a="$a --alert"
  (umask 077; printf '#!/bin/sh\nexport CONSOLE_URL=%s CONSOLE_TOKEN=%s\necho $$ > "$HOME/.mini-device/pid"\nexec sh "$HOME/.mini-device/device.sh" %s\n' "$(q "$CONSOLE_URL")" "$(q "$CONSOLE_TOKEN")" "$a" > "$dir/run")
  nohup sh "$dir/run" > "$dir/log" 2>&1 &
  if command -v crontab >/dev/null && { crontab -l 2>/dev/null | grep -v '\.mini-device/run'; echo '@reboot sh "$HOME/.mini-device/run" > "$HOME/.mini-device/log" 2>&1'; } | crontab -; then
    echo "已在后台上报，开机自动启动。取消：sh ~/.mini-device/device.sh uninstall"
  elif mkdir -p "${unit%/*}" && printf '[Unit]\nDescription=mini-console device report\n[Service]\nExecStart=/bin/sh %%h/.mini-device/run\nRestart=always\nRestartSec=30\n[Install]\nWantedBy=default.target\n' > "$unit" && stopbg && systemctl --user daemon-reload && systemctl --user enable --now mini-device 2>/dev/null && loginctl enable-linger 2>/dev/null; then
    echo "已在后台上报，开机自动启动（systemd 用户服务）。取消：sh ~/.mini-device/device.sh uninstall"
  else stop; rm -f "$unit"; nohup sh "$dir/run" > "$dir/log" 2>&1 &
    echo "已在后台上报。这台机器设不了开机自启，要自己加：sh ~/.mini-device/run"; fi
  exit 0
fi

# ---------- 规格，只查一次 ----------
esc() { printf %s "$1" | tr -d '\000-\037' | sed 's/\\/\\\\/g;s/"/\\"/g'; }
cores=$(grep -c '^cpu[0-9]' /proc/stat)
chip=$(awk -F': *' '/^(model name|Hardware|Model)/{print $2; exit}' /proc/cpuinfo)
[ -z "$chip" ] && [ -r /proc/device-tree/model ] && chip=$(tr -d '\0' < /proc/device-tree/model)
[ -z "$chip" ] && chip=$(uname -m)
memgb=$(awk '/^MemTotal/{g=$2/1048576; r=int(g+.999); if(r>8) r=int((r+1)/2)*2; print r}' /proc/meminfo)
if [ -z "$types" ]; then
  if [ -r /sys/devices/cpu_atom/cpus ]; then # Intel 大小核
    types=$(awk -v n="$cores" '{k=split($0,a,",");for(i=1;i<=k;i++){m=split(a[i],b,"-");for(j=b[1];j<=(m>1?b[2]:b[1]);j++)e[j+0]=1}} END{for(i=0;i<n;i++)s=s (e[i]?"E":"P");print s}' /sys/devices/cpu_atom/cpus)
  elif [ -r /sys/devices/system/cpu/cpu0/cpu_capacity ]; then # ARM 大小核
    types=$(i=0; while [ $i -lt "$cores" ]; do cat /sys/devices/system/cpu/cpu$i/cpu_capacity; i=$((i+1)); done | awk '{c[NR]=$1;if($1>m)m=$1} END{for(i=1;i<=NR;i++)s=s (c[i]<m*.7?"E":"P");print s}')
  fi
fi
case $types in *[!PEM]*) types= ;; *E*|*M*) ;; *) types= ;; esac; [ ${#types} = "$cores" ] || types=
gpukind=; gpu_name=; amd=
if command -v nvidia-smi >/dev/null && gpu_name=$(nvidia-smi --query-gpu=name --format=csv,noheader 2>/dev/null | head -1) && [ -n "$gpu_name" ]; then gpukind=nv
else gpu_name=; for f in /sys/class/drm/card*/device/gpu_busy_percent; do [ -r "$f" ] && { amd=$f; gpukind=amd; gpu_name="AMD GPU"; break; }; done
  [ -z "$gpukind" ] && for f in /sys/class/devfreq/*gpu*/load; do [ -r "$f" ] && { amd=$f; gpukind=mali; gpu_name="Mali GPU"; break; }; done; fi
# 只算真网卡和整块硬盘，虚拟网桥和分区会重复计
nets=; for d in /sys/class/net/*; do [ -e "$d/device" ] && nets="$nets ${d##*/}"; done
[ -z "$nets" ] && nets=$(awk '$2=="00000000"{print $1; exit}' /proc/net/route)
disks=; for d in /sys/block/*; do [ -e "$d/device" ] && disks="$disks ${d##*/}"; done
temps=; for h in /sys/class/hwmon/hwmon*; do case $(cat "$h/name" 2>/dev/null) in coretemp|k10temp|zenpower|cpu_thermal|soc_thermal) for f in "$h"/temp*_input; do [ -r "$f" ] && temps="$temps $f"; done ;; esac; done
[ -z "$temps" ] && for z in /sys/class/thermal/thermal_zone*; do case $(cat "$z/type" 2>/dev/null) in *cpu*|*pkg*|*soc*|*package*) temps="$temps $z/temp" ;; esac; done

spec="\"chip\":\"$(esc "$chip")\",\"cores\":$cores,\"types\":\"$types\",\"mem_gb\":$memgb"
gpuspec='"gpu_cores":16,"discrete":true'; [ "$gpukind" = mali ] && gpuspec='"gpu_cores":4'
[ -n "$gpukind" ] && spec="$spec,$gpuspec,\"gpu_name\":\"$(esc "$gpu_name")\""
head="\"id\":\"$id\",\"every\":$([ $alert = 1 ] && echo "$every" || echo 0)"
[ -n "$name" ] && head="$head,\"name\":\"$(esc "$name")\""

snap() { awk '{print $1}' /proc/uptime; grep '^cpu[0-9]' /proc/stat; sed 's/^/net /;s/:/ /' /proc/net/dev; sed 's/^/disk /' /proc/diskstats 2>/dev/null; }
old=$(snap); bad=0
while :; do
  sleep "$every"
  new=$(snap); gpu=; watts=; t=
  case $gpukind in
    nv) gpu=$(nvidia-smi --query-gpu=utilization.gpu --format=csv,noheader,nounits 2>/dev/null | head -1 | tr -dc 0-9.) ;;
    amd) gpu=$(cat "$amd" 2>/dev/null) ;;
    mali) gpu=$(cut -d@ -f1 "$amd" 2>/dev/null | tr -dc 0-9) ;;
  esac
  [ -n "$temps" ] && t=$(cat $temps 2>/dev/null | awk '$1>m{m=$1} END{if(m>0)printf "%.1f",m/1000}')
  body=$({ echo A; echo "$old"; echo B; echo "$new"; } | awk -v nets=" $nets " -v disks=" $disks " '
    $1=="A"||$1=="B"{s=$1;up=1;next} up{T[s]=$1;up=0;next}
    /^cpu/{i=substr($1,4)+0;t=0;for(k=2;k<=9;k++)t+=$k;tot[s,i]=t;idl[s,i]=$5+$6;if(i>=n)n=i+1;next}
    $1=="net"&&index(nets," " $2 " "){ni[s]+=$3;no[s]+=$11}
    $1=="disk"&&index(disks," " $4 " "){dr[s]+=$7*512;dw[s]+=$11*512}
    function r(a,b){return b>a?(b-a)/dt:0}
    END{dt=T["B"]-T["A"];if(dt<=0)dt=1;for(i=0;i<n;i++){d=tot["B",i]-tot["A",i];v=d>0?100*(1-(idl["B",i]-idl["A",i])/d):0;if(v<0)v=0;if(v>100)v=100;l=l (i?",":"") sprintf("%.1f",v)}
      printf "\"load\":[%s],\"net_in\":%.0f,\"net_out\":%.0f,\"disk_read\":%.0f,\"disk_write\":%.0f",l,r(ni["A"],ni["B"]),r(no["A"],no["B"]),r(dr["A"],dr["B"]),r(dw["A"],dw["B"])}')
  old=$new
  mem=$(awk '/^MemTotal/{t=$2} /^MemAvailable/{a=$2} END{printf "%.0f",(t-a)/1024}' /proc/meminfo)
  json="{$head,\"mem\":$mem${gpu:+,\"gpu\":$gpu},\"device\":{$spec,$body${t:+,\"temp\":$t}}}"
  if err=$(printf 'header = "Authorization: Bearer %s"\n' "$CONSOLE_TOKEN" | curl -sS -m 5 --noproxy '*' -K - -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -d "$json" "$CONSOLE_URL/api/v1/report" 2>&1) && [ "$err" = 200 ]; then
    [ $bad = 1 ] && echo "已恢复上报"; bad=0
  else [ $bad = 0 ] && echo "上报失败，会继续重试：$err" >&2; bad=1; fi
done
