#!/usr/bin/env bash
# T191：在 macOS 真机上验证「未签名 EverGate」能否以可接受的方式运行。
# 逐步输出 PASS / FAIL / INFO 与系统版本，把整段输出原样回传到 T191 进度行即可。
#
# 用法：bash scripts/verify-macos-unsigned.sh <未签名二进制 | EverGate.app> [端口]
# 产物：Mac 上 `make build-all` 的 bin/evergate-darwin-arm64，或 CI macOS job 的 artifact。

set -uo pipefail

target="${1:?usage: verify-macos-unsigned.sh <binary|EverGate.app> [port]}"
port="${2:-18791}"

pass=0
fail=0
ok() { printf 'PASS  %s\n' "$1"; pass=$((pass + 1)); }
bad() { printf 'FAIL  %s\n' "$1"; fail=$((fail + 1)); }
info() { printf 'INFO  %s\n' "$1"; }

if [[ "$(uname -s)" != "Darwin" ]]; then
  printf 'FAIL  只能在 macOS 上运行（当前 %s）\n' "$(uname -s)"
  exit 2
fi

printf '== 环境 ==\n'
sw_vers
printf 'arch: %s\n' "$(uname -m)"

if [[ -d "$target" ]]; then
  binary="$target/Contents/MacOS/evergate"
  bundle="$target"
else
  binary="$target"
  bundle=""
fi
if [[ ! -x "$binary" ]]; then
  bad "可执行文件不存在或不可执行：$binary"
  exit 2
fi

printf '\n== 产物 ==\n'
if xattr -p com.apple.quarantine "$target" >/dev/null 2>&1; then
  info "带 com.apple.quarantine（浏览器 / 邮件下载会写入）；Gatekeeper 会在首次启动时评估"
  quarantine=present
else
  ok "无 com.apple.quarantine（curl / Homebrew / npm 解包不会写入）"
  quarantine=absent
fi
signature="$(codesign -dv "$binary" 2>&1 | sed -n 's/^Signature=//p')"
if [[ "$signature" == "adhoc" ]]; then
  ok "签名为 adhoc（Go 链接器自动生成，Apple Silicon 可运行）"
else
  info "codesign 签名形态：${signature:-无}（未签名 / 非 adhoc）"
fi
if [[ -n "$bundle" ]]; then
  if /usr/libexec/PlistBuddy -c 'Print :LSUIElement' "$bundle/Contents/Info.plist" >/dev/null 2>&1; then
    ok ".app 声明 LSUIElement（菜单栏应用，无 Dock 图标）"
  else
    info ".app 未声明 LSUIElement；菜单栏模式仍由运行时 Accessory 策略决定"
  fi
fi

tmp="$(mktemp -d /tmp/evergate-verify.XXXXXX)"
config="$tmp/evergate.yml"
cat >"$config" <<EOF
server:
  host: 127.0.0.1
  port: $port
  open_browser: false
  admin_loopback_only: true
storage:
  sqlite_path: $tmp/data/evergate.db
EOF
mkdir -p "$tmp/data"

printf '\n== 隔离启动（端口 %s，数据目录 %s）==\n' "$port" "$tmp"
EVERGATE_CONFIG="$config" "$binary" >"$tmp/stdout.log" 2>"$tmp/stderr.log" &
pid=$!
healthy=""
for _ in $(seq 1 50); do
  if curl -fsS "http://127.0.0.1:$port/healthz" >/dev/null 2>&1; then
    healthy=1
    break
  fi
  if ! kill -0 "$pid" 2>/dev/null; then
    break
  fi
  sleep 0.2
done
if [[ -n "$healthy" ]]; then
  ok "/healthz 200（pid $pid）"
else
  bad "进程未在 10 秒内就绪；stdout/stderr 见 $tmp"
fi

printf '\n== 进程形态 ==\n'
if kill -0 "$pid" 2>/dev/null; then
  background="$(osascript -e 'tell application "System Events" to get name of every process whose background only is true' 2>/dev/null || true)"
  if [[ -n "$background" ]]; then
    if tr ',' '\n' <<<"$background" | grep -qi evergate; then
      ok "System Events 报告 EverGate 为 background only（Accessory 策略生效，无 Dock 图标）"
    else
      info "System Events 的 background only 列表里没有 EverGate：$background"
    fi
  else
    info "无法查询 System Events（需要自动化权限）；请目视确认菜单栏出现 EG 图标且 Dock 无图标"
  fi
fi

printf '\n== 单实例 ==\n'
EVERGATE_CONFIG="$config" "$binary" >"$tmp/second.log" 2>&1 &
pid2=$!
second_exited=""
for _ in $(seq 1 100); do
  if ! kill -0 "$pid2" 2>/dev/null; then
    second_exited=1
    break
  fi
  sleep 0.1
done
if [[ -n "$second_exited" ]] && curl -fsS "http://127.0.0.1:$port/healthz" >/dev/null 2>&1; then
  ok "第二份实例在数秒内退出，第一份继续服务"
else
  bad "第二份实例未退出或第一份失联（见 $tmp/second.log）"
  kill "$pid2" 2>/dev/null || true
fi

printf '\n== 优雅退出 ==\n'
kill -TERM "$pid" 2>/dev/null || true
exited=""
for _ in $(seq 1 300); do
  if ! kill -0 "$pid" 2>/dev/null; then
    exited=1
    break
  fi
  sleep 0.1
done
if [[ -n "$exited" ]]; then
  ok "SIGTERM 后 30 秒内退出"
else
  bad "SIGTERM 后 30 秒内未退出，强制结束"
  kill -KILL "$pid" 2>/dev/null || true
fi
if curl -fsS "http://127.0.0.1:$port/healthz" >/dev/null 2>&1; then
  bad "/healthz 退出后仍可达"
else
  ok "退出后 /healthz 不可达"
fi

printf '\n== 清理 ==\n'
rm -rf "$tmp"
printf '结果：PASS=%d FAIL=%d（quarantine=%s）\n' "$pass" "$fail" "$quarantine"
[[ "$fail" -eq 0 ]]
