xpilot —— Linux 部署说明
========================

这是 xpilot 的 Linux 发行包。解压后目录里有两个文件：

    xpilot        单文件程序（ELF 静态链接，约 60 MB），已带可执行权限
    README.txt    本文件

（另外还有一个 diagnose.sh —— 外网打不开控制台时跑一下就知道卡在哪一环，
详见第六节。）


一、跑起来
----------

    chmod +x xpilot        # 一般不需要，包里已经设好 0755
    ./xpilot

程序是常驻服务：启动后拉起 Web 控制台与 xray 代理实例，Ctrl+C 退出。

    Web 控制台   http://127.0.0.1:6001/   ← 默认只监听本机，外网打不开
    PAC 地址     http://127.0.0.1:6001/pac
    代理端口     127.0.0.1:10808（HTTP / SOCKS5 混合）

主实例监听 0.0.0.0:10808，局域网内的手机/电脑可以把「本机局域网 IP:10808」
直接填成 HTTP 代理接入，不必走 PAC。

要让外网的浏览器打开控制台（部署到服务器的场景），看下一节。


二、开放外网访问（部署到服务器必看）
------------------------------------

默认情况下控制台只监听 127.0.0.1，**外网访问不了** —— 这是有意为之：
控制台上能看到订阅地址、节点链接（等于你的代理凭据），还能改参数、关程序，
裸奔出去等于把家门敞开。

要让外网能打开，三种方式任选其一（优先级：环境变量 > 网页设置 > 配置文件）：

方式一：环境变量（推荐，systemd 里写两行最省事）

    XPILOT_WEB_LISTEN=0.0.0.0 XPILOT_WEB_TOKEN=你自己想好的令牌 ./xpilot

方式二：直接改配置文件（首次运行后生成）

    vi ~/.config/xpilot/config/xpilot.json

    "webListen": "0.0.0.0",
    "webToken": "你自己想好的令牌"

方式三：先在本机开一次，进网页的"参数设置"页改这两项，再重启程序
（webListen 改完必须重启才生效）

注意：

- 令牌可以留空让程序自动生成一个，但**对外监听时留空一定会自动补一个**，
  不会让控制台裸奔。自动生成的令牌会打印在日志里，也写进 xpilot.json。
- 想彻底关闭外网访问，把 webListen 改回 127.0.0.1 再重启即可。
- 令牌改了以后要重启才生效（浏览器那边清一下 Cookie 或重新登录）。

拿到令牌后，浏览器打开：

    http://<服务器IP>:6001/

会跳到登录页，粘贴令牌登录。登录状态存在 Cookie 里（HttpOnly，30 天有效）。
也可以直接用带令牌的链接打开，程序会自动种 Cookie 并跳转到干净地址：

    http://<服务器IP>:6001/?token=你的令牌

命令行 / 脚本用请求头更方便：

    curl -H "X-Access-Token: 你的令牌" http://127.0.0.1:6001/api/config

PAC 地址也带令牌（浏览器取 PAC 脚本时不带 Cookie，只能靠 URL 参数带），
所以系统代理不受鉴权影响，PAC 地址可以在控制台首页直接复制。

安全提醒：

- 控制台走的是 HTTP，令牌是明文传输的。公网访问请务必在前面套一层
  HTTPS（Caddy / Nginx / Cloudflare Tunnel 都行），或者只在内网开放。
- **不要用 Nginx 反代到 127.0.0.1:6001** —— 反代是从本机连过去的，
  源 IP 就是 127.0.0.1，能绕过来源限制，等于把控制台直接开到公网。
  正确做法是让反代自己校验令牌，或干脆走 SSH 隧道。
- 主实例的代理端口 10808 是**无鉴权**的（mixed 入站 noauth），
  局域网内任何设备都能拿它当代理用。放到公网上务必自己加防火墙规则。


三、运行期文件在哪
------------------

Linux 上没有 %AppData%，数据目录按 XDG 规范落在：

    $XDG_CONFIG_HOME/xpilot/     （默认 ~/.config/xpilot/）

里面三个子目录：

    html/     首次运行从二进制里释放出来的资源：控制台页面、PAC 规则、
              geoip.dat / geosite.dat（xray 分流用的归属地库）
    config/   xpilot.json（运行参数）、config.json（当前节点）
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

   Web 控制台本身始终只监听 127.0.0.1，不受影响。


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

（不写 Environment 两行就是默认只听 127.0.0.1，只在本机访问。）


六、常见问题
------------

Q: 外网打不开控制台

A: 先跑包里的诊断脚本，它会逐环节排查并给出结论：

    chmod +x diagnose.sh && ./diagnose.sh

最常见的三个原因：
  1) 控制台还只监听 127.0.0.1 —— 看启动日志那行「Web 控制台: http://...」
     是不是 127.0.0.1；改成 0.0.0.0 后**必须重启进程**
  2) 云服务器安全组没放行 6001 —— 阿里云/腾讯云/AWS 默认只放行 22/80/443，
     去控制台的安全组入方向规则加一条 TCP 6001
  3) 用错地址 —— 服务器在 NAT 后面（没有独立公网 IP）时，公网 IP 也访问不到，
     要用内网地址 + VPN，或者在路由器上做端口映射

Q: 启动报 "HTTP 服务启动失败，进程退出: listen tcp 127.0.0.1:6001: bind: address already in use"

A: 6001 端口被别的进程占了（常见于本机已经跑了一个 xpilot）。
   查出来换掉或者先停掉那个进程：

       ss -lntp | grep 6001

Q: 局域网设备连不上 10808

A: 确认主实例跑起来了（控制台首页能看到"运行中"），
   防火墙/安全组要放行 10808，客户端填的是本机的局域网 IP 而不是 127.0.0.1。

Q: 从外网打不开控制台（一直转圈 / 连接被拒）

A: 依次排查：
   1) 控制台是不是只监听了 127.0.0.1？改 webListen 或设 XPILOT_WEB_LISTEN=0.0.0.0
   2) 改完重启程序了吗？（webListen 只在启动时读一次）
   3) 服务器安全组 / 防火墙放行 6001 了吗？
   4) 打开后应该跳到登录页 —— 如果跳登录页就说明网络是通的，输令牌即可

Q: 令牌在哪看

A: 启动日志里有一行「访问令牌: xxxx」；也可以在
   ~/.config/xpilot/config/xpilot.json 的 webToken 字段看。
   systemd 部署的话用 journalctl -u xpilot 看。

Q: 页面一直跳回登录页

A: Cookie 没存上。检查浏览器是不是禁了 Cookie，
   或者令牌改过了（改了要重新登录）。也可以直接用
   http://<服务器IP>:6001/?token=你的令牌 打开。

Q: 提示 geoip.dat / geosite.dat 缺失

A: 正常情况下不会缺——这两个库已经内嵌进二进制，首次运行自动释放。
   如果 html/ 目录被手工清空过，重启一次即可重新释放。

Q: 想看程序在干什么

A: 日志在 ~/.config/xpilot/logs/ 下，最完整的是 xpilot.log。
   控制台网页（6001 端口）里也有实时状态和访问日志。
