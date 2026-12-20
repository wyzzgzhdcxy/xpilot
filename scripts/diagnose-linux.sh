#!/bin/bash
# xpilot PAC 外网访问诊断
#
# 用法：把本文件和 xpilot 放在同一目录，然后
#     chmod +x diagnose.sh && ./diagnose.sh
#
# 逐环节排查"外网无法读取 PAC"，最后给出结论。

PORT=6001
BIN="$(dirname "$0")/xpilot"

hr() { echo "────────────────────────────────────────"; }

echo "════════ xpilot PAC 外网访问诊断 ════════"
echo

# ---------- 1. 进程在不在 ----------
hr
echo "【1】进程状态"
if pgrep -af 'xpilot' | grep -v grep | grep -v diagnose; then
    :
else
    echo "  ✗ 没找到 xpilot 进程 —— 程序根本没在运行"
    echo "    先起来：$BIN"
    exit 1
fi
PID=$(pgrep -f "$BIN" | head -1)
[ -z "$PID" ] && PID=$(pgrep -x xpilot | head -1)
echo "  ✓ 进程 PID: $PID"

# ---------- 2. 监听在哪 ----------
hr
echo "【2】监听地址（关键）"
LISTEN=$(ss -lntp 2>/dev/null | grep ":$PORT")
if [ -z "$LISTEN" ]; then
    echo "  ✗ $PORT 端口没有监听 —— 程序可能已退出，看日志："
    DATA=$(cat /proc/$PID/environ 2>/dev/null | tr '\0' '\n' | grep '^XDG_CONFIG_HOME=' | cut -d= -f2)
    [ -z "$DATA" ] && DATA="$HOME/.config"
    tail -20 "$DATA/xpilot/logs/xpilot.log" 2>/dev/null | sed 's/^/    /'
    exit 1
fi
echo "$LISTEN" | sed 's/^/  /'
if echo "$LISTEN" | grep -qE '127\.0\.0\.1:|\[::1\]:'; then
    echo "  ✗ 只监听回环 —— 外网访问不到（这是默认的安全设置，不是故障）"
    echo "    改成对外监听："
    echo "      XPILOT_WEB_LISTEN=0.0.0.0 XPILOT_WEB_TOKEN=你的令牌 $BIN"
    echo "    或在参数设置中将控制台监听地址改为「允许外网访问」"
    echo "    改完必须重启进程才生效。"
elif echo "$LISTEN" | grep -qE '0\.0\.0\.0:|\*:|\[::\]:'; then
    echo "  ✓ 对外监听正常，接着往下看"
fi

# ---------- 3. 生效的配置 ----------
hr
echo "【3】生效的配置"
DATA=$(cat /proc/$PID/environ 2>/dev/null | tr '\0' '\n' | grep '^XDG_CONFIG_HOME=' | cut -d= -f2)
[ -z "$DATA" ] && DATA="$HOME/.config"
echo "  数据目录: $DATA/xpilot"
DB="$DATA/xpilot/xpilot.db"
[ -f "$DB" ] || DB="$DATA/xpilot/reports.db"   # 兼容尚未启动新版完成迁移的旧安装
if [ -f "$DB" ]; then
    if command -v sqlite3 >/dev/null 2>&1; then
        sqlite3 -header -readonly "$DB" "SELECT key,value FROM settings WHERE key IN ('webListen','lanPac');"
    else
        echo "  已找到 $(basename "$DB")，请在桌面端查看监听设置"
    fi
else
    echo "  ✗ 找不到 xpilot.db"
fi

# ---------- 4. 进程实际拿到的环境变量 ----------
hr
echo "【4】进程实际的环境变量"
ENVX=$(cat /proc/$PID/environ 2>/dev/null | tr '\0' '\n' | grep '^XPILOT_')
if [ -n "$ENVX" ]; then
    echo "$ENVX" | sed -e 's/^XPILOT_WEB_TOKEN=.*/XPILOT_WEB_TOKEN=***/' -e 's/^/  /'
else
    echo "  （没有 XPILOT_* 环境变量 → 使用数据库参数）"
fi

# ---------- 5. 本机自测 ----------
hr
echo "【5】本机自测（排除程序自身问题）"
CODE=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "http://127.0.0.1:$PORT/pac" 2>/dev/null)
echo "  127.0.0.1:$PORT → $CODE"
case "$CODE" in
    200|403) echo "  ✓ PAC 服务可达（403 表示需要令牌）" ;;
    000)     echo "  ✗ 连不上 —— 程序有问题，不是网络问题" ;;
    *)       echo "  ? 异常状态码 $CODE" ;;
esac

# ---------- 6. 本机地址 ----------
hr
echo "【6】本机可用地址"
ip -4 -o addr show scope global 2>/dev/null | awk '{print "  "$2"  "$4}' || echo "  （取不到）"

# ---------- 7. 防火墙 ----------
hr
echo "【7】主机防火墙"
FOUND=0
if command -v ufw >/dev/null 2>&1; then
    echo "  ufw:"; sudo -n ufw status 2>/dev/null | sed 's/^/    /' || echo "    （需要 sudo）"
    FOUND=1
fi
if command -v firewall-cmd >/dev/null 2>&1; then
    echo "  firewalld 放行端口:"; sudo -n firewall-cmd --list-ports 2>/dev/null | sed 's/^/    /' || echo "    （需要 sudo）"
    FOUND=1
fi
if command -v iptables >/dev/null 2>&1; then
    echo "  iptables INPUT 规则（涉及 $PORT 的）:"
    sudo -n iptables -L INPUT -n 2>/dev/null | grep -E "$PORT|ACCEPT" | head -10 | sed 's/^/    /' || echo "    （需要 sudo 或无规则）"
    FOUND=1
fi
[ "$FOUND" -eq 0 ] && echo "  （没装 ufw / firewalld / iptables）"

# ---------- 8. 结论 ----------
hr
echo "【8】结论"
echo "  如果上面【2】显示已对外监听、【5】本机自测正常，【7】也没有拦 ——"
echo "  那就是【云服务器安全组】没放行 $PORT 端口。"
echo "  这是最常见的原因：阿里云/腾讯云/AWS 的安全组默认只放行 22/80/443。"
echo "  去控制台的安全组入方向规则里加一条 TCP $PORT 即可。"
echo
echo "  另外确认浏览器里用的是【6】里的哪个地址："
echo "    服务器在 NAT 后面（没有独立公网 IP）时，公网 IP 也访问不到，"
echo "    得用内网地址 + VPN/内网穿透，或者在路由器上做端口映射。"
hr
