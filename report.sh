#!/bin/zsh
# 向 mini-console 报到。部署在 mini 的 Console/scripts/report。
#   report <id> [ok|warn|bad] [说明] [--name 名称] [--group 分组] [--every 秒] [--metric 名字:数值:单位]…
#          [--pid 进程号 | --cpu % --gpu % --mem MB] [--progress 0到100] [--version 版本] [--uptime 秒] [--running]
#   report run <id> [同上的选项] -- 命令…     跑命令，自动报开始、成功/失败、用时、平均 CPU、内存峰值；退出码原样返回
# 令牌读 Console/data/ingest-token；CONSOLE_URL、CONSOLE_TOKEN 可覆盖。上报失败只写一行到 stderr，不影响主流程。
dir=${0:A:h}
url=${CONSOLE_URL:-http://127.0.0.1:8780}
token=${CONSOLE_TOKEN:-$(cat "$dir/../data/ingest-token" 2>/dev/null)}
wrap=0; [[ $1 == run ]] && { wrap=1; shift; }
id=$1; [[ -z $id ]] && { sed -n '2,6p' "$0"; exit 64; }; shift
args=(--data-urlencode "id=$id"); state=ok; msg=""
if (( ! wrap )); then
  [[ $1 == (ok|warn|bad) ]] && { state=$1; shift; }
  [[ -n $1 && $1 != --* ]] && { msg=$1; shift; }
fi
while (( $# )); do
  case $1 in
    --) shift; break ;;
    --running) args+=(--data-urlencode "running=1"); shift ;;
    --name|--group|--every|--metric|--note|--url|--port|--label|--pid|--cpu|--gpu|--mem|--progress|--version|--uptime|--took) args+=(--data-urlencode "${1#--}=$2"); shift; (( $# )) && shift ;;
    *) echo "report: 不认识的参数 $1" >&2; exit 64 ;;
  esac
done
send() { # 令牌走标准输入，不出现在进程列表里
  print -r -- "header = \"Authorization: Bearer $token\"" | curl -sS -f -m 5 -K - -o /dev/null --data-urlencode "status=$1" --data-urlencode "message=$2" "${@:3}" "${args[@]}" "$url/api/v1/report" || echo "report: 上报失败（不影响任务）" >&2
}
if (( wrap )); then
  (( $# )) || { echo "report run：-- 后面要写命令" >&2; exit 64; }
  zmodload zsh/datetime
  # 先报「开始」：控制台据此显示执行中，并统计这个进程和子进程的负载。放后台，不耽误任务
  send ok "" --data-urlencode "running=1" --data-urlencode "pid=$$" 2>/dev/null & beg=$!
  use=""; pre=()
  if whence -p -- "$1" >/dev/null && use=$(mktemp -t report 2>/dev/null); then pre=(/usr/bin/time -l -o "$use"); fi
  t0=$EPOCHREALTIME
  "${pre[@]}" "$@"; rc=$?
  took=$(printf %.2f $(( EPOCHREALTIME - t0 )))
  more=(--data-urlencode "took=$took")
  if [[ -s $use ]]; then
    more+=($(awk -v n="$(sysctl -n hw.ncpu)" '/ real / && $1>0 {printf "--data-urlencode cpu=%.1f ", ($3+$5)*100/$1/n} /maximum resident/ {printf "--data-urlencode mem=%.1f ", $1/1048576}' "$use"))
  fi
  [[ -n $use ]] && rm -f "$use"
  wait $beg 2>/dev/null
  if (( rc )); then send bad "退出码 $rc" "${more[@]}"; else send ok "" "${more[@]}"; fi
  exit $rc
fi
send $state "$msg"
exit 0
