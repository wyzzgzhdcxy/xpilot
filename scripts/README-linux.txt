xpilot —— Linux 部署说明
========================

这是 xpilot 的 Linux 发行包。解压后目录里有两个文件：

    xpilot        单文件程序（ELF 静态链接，约 60 MB），已带可执行权限
    README.txt    本文件

（另外还有一个 diagnose.sh —— 外网无法读取 PAC时跑一下就知道卡在哪一环，
详见第六节。）


一、跑起来
----------

    chmod +x xpilot        # 一般不需要，包里已经设好 0755
    ./xpilot

控制台在桌面窗口中打开，6001 端口仅提供 PAC。

    PAC 地址     http://127.0.0.1:6001/pac
    代理端口     127.0.0.1:10808（HTTP / SOCKS5 混合）

主实例监听 0.0.0.0:10808，局域网内的手机/电脑可以把「本机局域网 IP:10808」
直接填成 HTTP 代理接入，不必走 PAC。

二、开放 PAC 外网访问
--------------------

默认仅本机可访问。需要对外提供 PAC 时，在桌面「参数设置」选择
「控制台监听地址」中的「允许外网访问」，保存并重启。也可用环境变量覆盖。

    XPILOT_WEB_LISTEN=0.0.0.0 XPILOT_WEB_TOKEN=你自己想好的令牌 ./xpilot

对外监听时若没有令牌，程序会自动生成。可在「路由规则」页复制 PAC 地址。

    http://<服务器IP>:6001/pac?token=你的令牌

- PAC 地址中的令牌会通过 HTTP 明文传输，请仅在可信网络使用。
- 主实例的代理端口 10808 是**无鉴权**的（mixed 入站 noauth），
  局域网内任何设备都能拿它当代理用。放到公网上务必自己加防火墙规则。


三、运行期文件在哪
------------------

Linux 上没有 %AppData%，数据目录按 XDG 规范落在：

    $XDG_CONFIG_HOME/xpilot/     （默认 ~/.config/xpilot/）

运行数据包括：

    html/     首次运行从二进制里释放出来的资源：
              geoip.dat / geosite.dat（xray 分流用的归属地库）
    config/   config.json（当前节点）
    xpilot.db  运行参数、选点报告和 PAC 域名清单（SQLite，旧名 reports.db 自动迁移）
    logs/     xpilot.log、xpilot-access.log、xpilot-error.log

程序是单文件、全资源内嵌的：拷这一个二进制过去就能跑，不用另外准备资源。


四、怎么让流量走代理
--------------------

Linux 的"系统代理"是桌面环境（GNOME）的概念，不是内核概念，分两种情况：

1) GNOME 桌面（Ubuntu / Debian / Fedora 带 GNOME 的版本）

   程序会自动通过 gsettings 把系统代理设成 PAC 模式：

       gsettings set org.gnome.system.proxy mode 'auto'
       gsettings set org.gnome.system.proxy autoconfig url 'http://127.0.0.1:6001/pac?xxxx'

   浏览器/系统设置里的代理会自动跟着变，不需要手动操作。

   注意：这需要安装了 org.gnome.system.proxy 这套 schema，并且有图形会话
   （有 DBUS_SESSION_BUS_ADDRESS）。KDE、XFCE、纯服务器都没有这套 schema。

2) 服务器 / SSH 会话 / 容器（没有图形桌面）

   程序检测不到 GNOME 环境，不会去动系统代理（只会在日志里打印一行提示）。
   这时用环境变量接入：

       export http_proxy=http://127.0.0.1:10808
       export https_proxy=http://127.0.0.1:10808
       export all_proxy=socks5://127.0.0.1:10808

   想让整台机器的流量都走代理，把这几行写进 /etc/environment 或
   ~/.bashrc。需要 no_proxy 排除内网地址：

       export no_proxy=localhost,127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16

   桌面控制台不会通过 6001 端口对外开放。


五、开机自启（systemd）
----------------------

    sudo tee /etc/systemd/system/xpilot.service >/dev/null <<'EOF'
    [Unit]
    Description=xpilot proxy butler
    After=network-online.target

    [Service]
    Type=simple
    User=youruser
    WorkingDirectory=/opt/xpilot
    ExecStart=/opt/xpilot/xpilot
    Environment=XPILOT_WEB_LISTEN=0.0.0.0
    Environment=XPILOT_WEB_TOKEN=换成你自己的令牌
    Restart=always
    RestartSec=5

    [Install]
    WantedBy=multi-user.target
    EOF

    sudo systemctl daemon-reload
    sudo systemctl enable --now xpilot
    sudo systemctl status xpilot

日志看 journalctl：

    journalctl -u xpilot -f

（不写 Environment 两行时按数据库中的参数监听，默认仅本机。）


六、常见问题
------------

Q: 外网无法读取 PAC

A: 先跑包里的诊断脚本，它会逐环节排查并给出结论：

    chmod +x diagnose.sh && ./diagnose.sh

最常见的三个原因：
  1) PAC 只监听本机。查看启动日志中的「PAC 服务: http://...」
     是不是 127.0.0.1；改成 0.0.0.0 后**必须重启进程**
  2) 云服务器安全组没放行 6001 —— 阿里云/腾讯云/AWS 默认只放行 22/80/443，
     去控制台的安全组入方向规则加一条 TCP 6001
  3) 用错地址 —— 服务器在 NAT 后面（没有独立公网 IP）时，公网 IP 也访问不到，
     要用内网地址 + VPN，或者在路由器上做端口映射

若 /pac 返回 403，请从「路由规则」重新复制含令牌的地址。

Q: 启动报 "PAC 服务启动失败，进程退出: listen tcp 127.0.0.1:6001: bind: address already in use"

A: 6001 端口被别的进程占了（常见于本机已经跑了一个 xpilot）。
   查出来换掉或者先停掉那个进程：

       ss -lntp | grep 6001

Q: 局域网设备连不上 10808

A: 确认主实例跑起来了（控制台首页能看到"运行中"），
   防火墙/安全组要放行 10808，客户端填的是本机的局域网 IP 而不是 127.0.0.1。

Q: 提示 geoip.dat / geosite.dat 缺失

A: 正常情况下不会缺——这两个库已经内嵌进二进制，首次运行自动释放。
   如果 html/ 目录被手工清空过，重启一次即可重新释放。

Q: 想看程序在干什么

A: 日志在 ~/.config/xpilot/logs/ 下，最完整的是 xpilot.log。
   桌面控制台里也有实时状态和访问日志。
