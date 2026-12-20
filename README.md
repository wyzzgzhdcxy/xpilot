# xpilot

Windows 上常驻运行的**代理选点管家**：从机场订阅拉节点、按真实网络质量挑出最快的一个，
以**热替换**方式无感切换，并对外提供稳定的本地代理端口与 PAC 自动分流。

**Wails v3 桌面版**（原生窗口 + 系统托盘常驻），控制台内嵌在窗口内；`6001` 端口只提供 PAC；
单文件 exe，内嵌 xray-core **库**（不依赖外部 `xray.exe`），无控制台窗口，开机即静默运行。

---

## 目录

- [它解决什么问题](#它解决什么问题)
- [核心特性](#核心特性)
- [快速开始](#快速开始)
- [局域网手机接入](#局域网手机接入)
- [远程访问控制台](#远程访问控制台)
- [工作原理](#工作原理)
  - [选点流水线](#选点流水线)
  - [双层分流架构](#双层分流架构)
  - [PAC 规则的结构与判定口径](#pac-规则的结构与判定口径)
  - [热替换（蓝绿切换）](#热替换蓝绿切换)
- [架构与模块](#架构与模块)
- [运行期文件](#运行期文件)
- [配置项](#配置项)
- [HTTP 接口](#http-接口)
- [控制台使用说明](#控制台使用说明)
- [PWA 支持](#pwa-支持)
- [构建与打包](#构建与打包)
- [测试](#测试)
- [关键设计决策](#关键设计决策)
- [已知限制与注意事项](#已知限制与注意事项)

---

## 它解决什么问题

机场订阅通常给你几十上百个节点，但：

- **节点质量差异极大**——延迟低的可能带宽很差，TXT 里看着都差不多。
- **锁的节点会失效**——昨晚还快的节点，今天可能已经挂了，但客户端不会自动换。
- **手动换节点要重启客户端**——正在下载的东西会断。次数多了非常烦。
- **全局代理会拖慢国内访问**——访问百度也要绕一圈国外，纯属浪费。

xpilot 的做法是：**定期把所有节点都真跑一遍，按实测速度挑冠军，然后把冠军原地换到正在监听的端口上**——
客户端一直连着 `127.0.0.1:10808`，中间换节点它完全不知道。同时用 PAC + xray 路由做两级分流，国内流量直连不绕路。

---

## 核心特性

| 特性 | 说明 |
|---|---|
| **实测选点** | 不是看延迟排名，而是真起 xray 实例下载测速，按实际吞吐量选冠军 |
| **零中断切换** | 热替换 proxy 出站，监听端口与实例全程不动，旧连接延迟 30 秒排空 |
| **两级分流** | PAC 决定「要不要走代理」，xray 路由决定「走节点还是直连」，国内流量不绕路 |
| **局域网可接入** | 代理端口监听 `0.0.0.0`，手机直接填「电脑 IP:10808」就能用，不必走 PAC |
| **单文件部署** | 一个 exe，内嵌 xray-core 与 geoip/geosite 资产，可在任意位置离线运行 |
| **桌面窗口** | Wails v3 原生窗口承载同一份控制台；关闭窗口收进托盘，代理继续跑；重复启动只唤醒已有窗口 |
| **桌面控制台** | 参数设置、路由规则查看、访问日志、PAC 编辑，全部在桌面窗口内完成 |
| **PAC 专用端口** | `6001` 只返回 PAC 文件，不暴露控制台页面与接口 |
| **实时状态刷新** | Wails 原生事件推送选点阶段、日志变更与报告保存；窗口重新显示时校准一次快照 |
| **掉线自愈** | 看门狗每 15 秒检查主实例，挂了就用现有配置原地拉起 |
| **失败兜底** | 所有节点都挂时，回退到预设的默认节点，不至于彻底断网 |
| **粘性选点** | 新最优节点若比当前节点快不到 20%，保持不动，避免无谓切换 |

---

## 快速开始

### 1. 编译

需要 Go 与 Node.js（控制台是 Vue 单页应用，Vite 构建出的 `frontend/dist` 会被内嵌进 exe）。

```powershell
# 方式一：Wails v3 桌面版（推荐；会先 npm install + vite build，再生成图标/清单资源）
wails3 task build

# 开发模式：改 Go / Vue 前端源码自动重建并重启窗口
wails3 task dev

# 方式二：用打包脚本（Wails 构建 + 部署到 D:\app_mgr\my）
pwsh -File scripts/build-local.ps1

# 只构建前端（go build 前需要已有 frontend/dist/index.html）
cd frontend; npm install; npm run build
```

> `-H=windowsgui` 让桌面版无控制台窗口；程序启动后控制台在桌面窗口内使用，`6001` 仅提供 PAC。

### 2. 运行

双击 `xpilot.exe`，或加入开机自启：

```powershell
# 注册表启动项（推荐）
reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v xpilot /t REG_SZ /d "E:\application\我的工具箱\xpilot.exe" /f

# 或者用计划任务（需要管理员权限）
schtasks /create /tn xpilot /tr "E:\application\我的工具箱\xpilot.exe" /sc onlogon /rl highest
```

想让开机自启时不弹窗口、直接进托盘，在启动命令后加 `-s`：

```powershell
reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v xpilot /t REG_SZ /d "\"E:\application\我的工具箱\xpilot.exe\" -s" /f
```

启动后程序会：

1. 在 `%AppData%\xpilot` 建好目录、释放内嵌资源
2. 关闭系统代理的「自动检测」、把 PAC 指向 `http://127.0.0.1:6001/pac`
3. 启动 PAC 文件服务（`http://127.0.0.1:6001/pac`）与主实例
4. 打开「xpilot 代理管家」桌面窗口，并进入常驻循环：健康检查 + 到期选点

桌面版的行为约定：

- **关闭窗口 ≠ 退出**：点右上角关闭只是把窗口收进系统托盘，代理与 PAC 服务继续运行。
- **托盘菜单**：显示控制台 / 打开数据目录 / 打开日志目录 / 退出 xpilot。
  从托盘「退出」会先清除系统 PAC、停掉内嵌 xray，再结束进程（控制台的关闭代理入口已移除）。
- **静默启动 `-s`**：`xpilot.exe -s` 启动时代理照常运行，但主窗口一开始就不显示，只有托盘图标；
  点托盘图标或「显示控制台」即可唤出。若已有实例在运行，再带 `-s` 启动会保持已有窗口状态不变
  （原本显示就继续显示，原本隐藏就继续隐藏），不弹窗也不打断；不带 `-s` 时仍会唤醒已有窗口。
- **单实例**：再次双击 exe 只会唤醒已有窗口，不会拉起第二套代理（带 `-s` 时例外，见上一条）。
- **管理员权限运行**：exe 清单声明 `requireAdministrator`，启动时由 Windows 弹出 UAC；
  这与其它共用 `%APPDATA%\MySuiteSharedWebView` 的 Wails v3 应用保持相同完整性级别。
- 控制台只在桌面窗口内提供（`frontend/dist` 内嵌进 exe）；`6001` 端口只返回 `/pac` 文件，
  不再提供控制台页面或 `/api` 接口。


### 3. 配置订阅

在桌面窗口打开 **参数设置** → 填入订阅地址（每行一个）→ 保存 → 回**运行状态**点「立即选点」。

首次运行没配订阅时会走兜底逻辑：用 `defaultNodeLink` 起主实例，保证有代理可用。

### 4. 让浏览器走代理

程序启动时已自动把系统代理设为 PAC 模式，Chrome / Edge / IE 等会自动跟随系统设置。
Firefox 默认不跟随系统 PAC，需要手动设置：
`设置 → 网络设置 → 自动代理配置 URL` 填 `http://127.0.0.1:6001/pac`。

---

## 局域网手机接入

主实例的 mixed 入站监听 `0.0.0.0:10808`，所以同一局域网内的手机、平板可以直接把
电脑当代理服务器用 —— **不需要走 PAC**，也不用改 PAC 文件里的 `PROXY 127.0.0.1:10808`
（在手机上那个地址指向手机自己，填了也连不上）。

### 手机端设置

| 系统 | 路径 | 填什么 |
|---|---|---|
| Android | Wi-Fi → 齿轮 → 高级设置 → 代理 → 手动 | 服务器 `电脑局域网IP`，端口 `10808` |
| iOS | 设置 → 无线局域网 → ⓘ → 配置代理 → 手动 | 服务器 `电脑局域网IP`，端口 `10808` |

`10808` 是 `mixed` 入站，**SOCKS5 与 HTTP 代理同端口**，两种代理类型都能填。
用 SOCKS5 时建议勾选「由代理解析域名」，域名原样交给远端节点解析，不受 DNS 污染影响。

### 手机走 PAC（自动分流）

如果希望手机也按 PAC 白名单分流（国外域名走代理、国内直连），而不是所有流量都交给电脑：

1. 在控制台「参数设置」勾选 **允许局域网设备（手机/平板）使用 PAC 代理**（`lanPac`），保存后重启程序。
   开启后 6001 端口只对局域网开放 `/pac`，
   控制台页面与 API 仍只允许本机访问，不会把订阅/节点信息暴露给局域网。
2. 重启后控制台「PAC 路由」页会显示局域网 PAC 地址（形如 `http://电脑局域网IP:6001/pac`），
   启动日志里也会打印；把它填到手机：
   - iPhone：Wi-Fi → ⓘ → 配置代理 → 自动 → 填 PAC 地址
   - Android：Wi-Fi 修改网络 → 高级 → 代理 → 自动（PAC）→ 填 PAC 地址
3. PAC 文件不用改：服务端会按请求使用的主机名，自动把 `127.0.0.1:10808` 改写为
   `电脑局域网IP:10808`（本机仍返回 `127.0.0.1:10808`）。
4. 防火墙需放行 TCP 6001（以及 10808）：

   ```powershell
   New-NetFirewallRule -DisplayName "xpilot 6001" -Direction Inbound -Action Allow -Protocol TCP -LocalPort 6001 -Profile Private
   ```

### 先决条件

1. **Windows 防火墙要放行 10808 的入站**。程序不会自动建规则，需要管理员 PowerShell 执行一次：

   ```powershell
   New-NetFirewallRule -DisplayName "xpilot 10808" -Direction Inbound -Action Allow -Protocol TCP -LocalPort 10808 -Profile Private
   ```

   `-Profile Private` 保证在公共网络（咖啡厅 Wi-Fi）下不开放。

2. **升级后要触发一次选点**。看门狗自愈路径 `StartMainFromConfig` 读的是磁盘上
   `config/config.json` 的原样内容，那份文件里的 `listen` 还是旧的 `127.0.0.1`。
   在控制台点一次「立即选点」，`applyWinner` 会用新配置重写它。

3. **分流照旧生效**。手机流量先交给电脑的 xray，再由 xray 路由判定：国内域名 / 国内 IP /
   内网地址 → 从电脑直连，其余 → 走当前选中的节点。和 PAC 模式的区别只是「谁来判」——
   PAC 是手机浏览器判，这里是 xray 判。

### 已知取舍

- **电脑关机，手机就彻底没网**。PAC 模式下电脑挂了国内网站还能直连，这里不行。
- **手机流量全部过电脑**，国内流量也不例外 —— 多一跳延迟，并占电脑上行带宽。
- **只有尊重系统代理的 app 生效**。Safari / Chrome 一定走；不少国内 app 自己建 socket
  不读系统代理，这些仍然直连。
- **UDP / QUIC 不走代理**。手机系统代理基本不代理 UDP，入站虽然开了 `udp: true`，实际用不上。
- **10808 没有鉴权**，同网段任何设备都能借用你的节点。

---

## 局域网 / 外网使用 PAC

**`6001` 端口只提供 `/pac` 文件**，不再提供控制台页面、PWA 资源或 `/api` 接口；
控制台只存在于桌面窗口内。PAC 服务默认**只监听 `127.0.0.1`**，外部设备访问不到。

要让其他设备使用 PAC：

1. **局域网设备**：在控制台「参数设置」勾选「允许局域网设备（手机/平板）使用 PAC 代理」，
   保存后重启程序。此时 6001 绑定 `0.0.0.0`，但只放行 `/pac`。
2. **外网 / 服务器**：在「参数设置」将「控制台监听地址」改为「允许外网访问」，保存并重启。6001 仅提供 PAC。
   支持环境变量覆盖（优先级更高）：

   ```bash
   XPILOT_WEB_LISTEN=0.0.0.0 XPILOT_WEB_TOKEN=你的令牌 ./xpilot
   ```

   **对外监听却没有令牌时，程序会自动生成一个**，不会让 PAC 服务裸奔。

## 访问令牌（仅 PAC）

- 启用 PAC 鉴权时，`/pac` 请求必须带令牌（Cookie / `?token=` / `X-Access-Token` 三选一）。
- 写进系统代理的 PAC 地址自动带 `?token=` 参数；浏览器取 PAC 脚本时不带 Cookie，只能靠 URL 参数。
- 可在启动日志里查看令牌。桌面端「路由规则」页显示含令牌的 PAC 地址。
- 令牌不对时 `/pac` 直接返回 403，不再跳转登录页（6001 已无页面可登录）。

## 安全提醒

- PAC 服务走的是 HTTP，令牌是**明文传输**的。公网访问请在前面套一层
  HTTPS（Caddy / Nginx / Cloudflare Tunnel 都行），或者只在内网开放。
- `10808` 代理端口是 **noauth 无鉴权**的，局域网内任何设备都能拿它当代理。
  放到公网上务必自己加防火墙规则。
- 反代到 `127.0.0.1:6001` 时，反代请求的源 IP 是本机，会绕过回环来源限制；
  对外时必须保证令牌校验生效。

---

## 工作原理

### 选点流水线

一次完整选点（`selectBest`）分七步：

```
订阅地址（可多个）
    │
    ▼
① 拉取订阅 ──────── 带 v2rayN UA，保证机场返回 base64 而非 clash YAML
    │              多行 base64 / 明文链接列表都能解
    ▼
② 协议过滤 ──────── 按 proto 匹配链接 scheme（默认只留 vless）
    │
    ▼
③ 按协议、地址和端口去重，保留同一地址的不同协议节点
    │
    ▼
④ TCP 连通测试 ──── 等价 telnet，1 秒超时，并发数由 workers 控制
    │              连不上的直接淘汰（不做无谓的 xray 实例开销）
    ▼
⑤ 逐节点起 xray 实测 ─ 每节点一个内存实例 + 随机本地端口
    │              先并发跑 3 次协议验证（≥2 次通过取中位数，否则淘汰）
    │              延迟按中位数算，抗抖动
    ▼
⑥ 候选节点下载测速 ── 延迟前 top 名（每 IP 只占一个名额）串行下载
    │              串行避免共享本机带宽互相干扰
    ▼
⑦ 选冠军 + 落地 ──── 下载速度最快者胜；当前节点若达最优 80% 则保持不动
热替换主实例出站 → 回写 config.json → 写入选点报告数据库
```

几个细节：

- **协议验证跑 3 次**：`probeLatency` 探测时必须真的能连通才算「协议可用」，避免只 TCP 通但协议配置错的节点混进候选。3 次里至少 2 次通过才保留，取中位数作为延迟（2 次通过时取较差那次）。这样能过滤掉时好时坏的抖动节点。
- **每 IP 只占一个名额**：机场经常在一台服务器上开十几个端口，如果按纯延迟排序，候选名单会被同一台机器包揽，测速就失去意义了。所以 `pickCandidates` 按 IP 去重。
- **当前节点保底入围**：正在使用的节点强制进入候选，让它和新挑战者同场竞技，避免「没测过就换掉」。
- **实测与生产共用配置生成逻辑**：`buildXrayConfig` 一个函数两处用。区别只在 `withRouting` 参数——测速实例传 `false` 跳过分流规则（省去 geoip/geosite 加载开销，且保证测速流量全部走节点）。

### 双层分流架构

```
浏览器请求 https://www.google.com
  │
  ├─ ① PAC 判定（在浏览器进程内执行）
  │     ├─ DIRECT ──────────────→ 浏览器直连（完全不经过 xpilot）
  │     └─ PROXY 127.0.0.1:10808 → 交给本地 xray
  │                                  │
  │                                  ▼
  └─────────────────── ② xray 路由判定（在 xpilot 进程内执行）
        ├─ 内网 IP / 国内域名 / 国内 IP ──→ direct（本机直连出去）
        └─ 其余 ────────────────────────→ proxy（当前选中的节点）
```

**两层各管一段，任何一层判为直连，流量都不会走节点。**

PAC 内容来自 `%AppData%\xpilot\html\pac`，是**用户自己的文件**，xpilot 不生成它（只在缺失时释放一份起始模板），
只负责通过 `http://127.0.0.1:6001/pac` 提供给系统。想加自定义分流规则直接改这个文件。

xray 路由则由 `buildXrayConfig` 写死，规则固定三条 + 一条兜底：

| 顺序 | 匹配条件 | 走向 | 说明 |
|---|---|---|---|
| 1 | 目标 IP ∈ `geoip:private` | direct | 127.0.0.1、192.168.x.x、10.x.x.x 等本机/内网地址 |
| 2 | 目标域名 ∈ `geosite:cn` | direct | 国内域名清单（baidu.com、qq.com 等） |
| 3 | 目标 IP ∈ `geoip:cn` | direct | 国内 IP 段，主要命中纯 IP 访问的目标 |
| 4 | 其余全部流量 | proxy | 未命中上述规则的走第一个出站，即当前节点 |

注意规则 2 与 3 用的是**两种不同的数据**：`geosite` 是**域名清单**（按域名匹配），
`geoip` 才是**IP 归属地库**（按 IP 段匹配，带国家码）。名字像，作用完全不同。

入站是 `mixed` 协议（socks5 与 http 同端口，允许 UDP），并开启流量嗅探（http/tls/quic）——
从 TLS SNI、HTTP Host 还原真实目标域名，否则域名规则匹配不到。

### PAC 规则的结构与判定口径

PAC 由程序**动态生成**，域名清单保存在 `%AppData%\xpilot\xpilot.db` 的 `pac_domains` 表（`html/pac` 仅作首次运行的默认种子，不再落盘）。规则是**域名白名单**模式，一句话就能说清：

> host 命中列表里的任一条 → 走代理；否则**直连**。

```javascript
var proxy = 'PROXY 127.0.0.1:10808;DIRECT;';
var proxyList = [ /* 6788 条域名 */ ];

function FindProxyForURL(url, host) {
    host = host.toLowerCase();
    return matchAny(host, proxyList) ? proxy : "DIRECT";
}

function matchAny(host, list) {
    for (var i = 0; i < list.length; i++) {
        var rule = list[i];
        if (host === rule || host.endsWith("." + rule)) return true;
    }
    return false;
}
```

**匹配规则**：`host === rule`（精确）或 `host.endsWith("." + rule)`（子域名）。
后者**必须带点** —— 否则 `notgoogle.com` 会被 `google.com` 误命中，是典型的后缀陷阱。
另外**不要用 `Array.includes()` 做匹配**：它只比精确相等，会漏掉 `api.github.com`
这类子域名，看起来「部分网站莫名直连」，很难排查。

**为什么不写成 `includes` 一行**：域名列表来自 gfwlist 转换工具，原始产出是
`[[], [域名…]]` 两层结构 + 奇偶交替（`rules[i%2]` 决定 DIRECT/PROXY）。
那是通用模板，为支持「任意多条规则」而设计；本项目只用一条白名单规则，
多余的层级已展开成平铺数组。转换与验证脚本在 `tools/`：

| 脚本 | 作用 |
|---|---|
| `tools/pac_rewrite.js` | 把 `html/pac.src`（转换工具产出的原始版）展开成简洁版 `html/pac` |
| `tools/pac_equiv.js` | **等价性验证**：把两版判定函数对 3.3 万个用例逐条比对 |
| `tools/bench_pac_frame.js` | **渲染性能实测**：通过 Edge CDP 量 PAC 域名清单的渲染开销（需先按脚本头注释启动 Edge 调试端口） |

添加单个域名时，在「PAC 规则」输入域名并点击「添加域名」。程序会检查格式和重复项，写入 `xpilot.db` 的 `pac_domains` 表，重新生成 PAC 并刷新系统 PAC。规则同时匹配子域名。首次启动会把旧版 `html/pac`（含用户手工添加的域名）或内嵌默认清单导入数据库，此后以数据库为准；清空清单后重启也不会被默认清单覆盖。

批量更新内嵌域名列表的流程：

```powershell
# 1. 用 gfwlist 转换工具生成原始版，存为 html/pac.src
# 2. 展开成简洁版
node tools/pac_rewrite.js
# 3. 验证行为等价（退出码 0 才算通过）
node tools/pac_equiv.js
```

**关于 `toLowerCase()`**：新版主动把 host 转小写，原版不做（依赖 PAC 规范
「host 由浏览器转小写」的保证）。规范内两者行为一致；一旦输入非小写，
原版会**静默直连**而新版正确判为代理 —— 属有意的健壮性改进。
`pac_equiv.js` 会把这类差异单独归类计数，不会与真正的逻辑差异混淆。

**关于渲染条数上限（200 条）**：域名清单全量 6788 条约 89KB、整页高 38000px，
一次性塞进 DOM 会让浏览器做 600+ 行的逐字符断行与布局。实测（赋值 + 强制同步布局）：

| 渲染条数 | 平均耗时 | 内容体积 | 页面高度 |
|---|---|---|---|
| 全量 6788 条 | 4.7 ~ 9.2 ms（最差可达 18.4 ms） | 89 KB | 38000 px |
| 1000 条 | 0.75 ms | 12.9 KB | 5514 px |
| 200 条 | 0.20 ms | 2.4 KB | 525 px |

全量渲染的最差耗时已超过 60fps 的 16.7ms 帧预算，输入时会掉帧；而**纯 JS 过滤只要
0.2ms** —— 所以瓶颈在 DOM 渲染，不在搜索算法。超出部分提示「继续输入缩小范围」。
完整列表始终可从 `%AppData%\xpilot\html\pac` 或 `/pac` 端点获取，页面只是查看器。

**关于卡片头部的 flex 排版**：`.fhead` 是 flex 容器，放了标题、路径、计数、搜索框四项。
两条容易踩的规则：

- 标题与计数必须 `flex:0 0 auto` + `white-space:nowrap`。否则空间不足时它们会被压到
  逐字换行 —— 中文标题尤其明显（「PAC 域名列表」会竖成一列）。空间让 `.fpath` 承担。
- 搜索框必须写成 `.fhead .pacsearch` 并放在通用规则 `input[type=text]{width:100%}`（第 114 行）
  **之后**。同优先级下后写的胜，否则搜索框会被拉满整行、并把路径挤成 0 宽。

**关于删除的 `endsWith` polyfill**：原版文件尾部有一大段
`if (!String.prototype.endsWith) { … }`（照抄自 MDN 官方 Polyfill 段落），
新版已删除。判断依据：

- 该 polyfill 是 gfwlist 转换工具在 2015 年前后为兼容老浏览器塞进模板的，
  属于通用兜底，与 Firefox 无关（注释里的 MDN 链接容易让人误以为是修
  Firefox 的 bug，实际不是）。
- `endsWith` 自 ES6（2015-09）进入基线，Firefox 17 起原生支持。
  如今在用的浏览器全都自带，这段代码是**纯空转**。
- PAC 跑在受限的 JS 沙箱（Firefox 为 SpiderMonkey）里，脚本作用域受限，
  DOM / `window` / 扩展 API 均不可用。在沙箱里改内建 `String.prototype`
  风险大于收益：若 `prototype` 属性只读或引擎禁用该操作，会**抛异常并
  中断整个 PAC 文件**，比不加更糟。
- 因此若未来真需要兼容极老引擎，**正确做法是不依赖 `endsWith`**
  （如 `host.slice(-(rule.length + 1)) === "." + rule`），而不是加回 polyfill。

新版实际语法依赖（已剥离注释实测）：仅 `var`、普通 `for` 循环、
`.endsWith()`、`.toLowerCase()` —— 未使用 `let`/`const`、箭头函数、
模板字符串、解构、`Array.includes()` 等任何其它 ES6+ 特性。

### 热替换（蓝绿切换）

这是「切换节点不断网」的核心。常规做法是杀掉旧实例、起新实例，中间有几秒断网。
xpilot 的做法是**只换出站，不动实例**：

```go
// xraycore.go: swapOutbound
obManager := x.inst.GetFeature(outbound.ManagerType()).(outbound.Manager)
oldHandler := obManager.GetHandler("proxy")

// 1. 把旧的 proxy 出站从路由表摘掉（仅摘表，不断开已有连接）
obManager.RemoveHandler(context.Background(), "proxy")

// 2. 挂上新的 proxy 出站
core.AddOutboundHandler(x.inst, newHandlerConfig)

// 3. 旧出站延迟 30 秒关闭，让在途连接自然排空
go func() {
    time.Sleep(30 * time.Second)
    oldHandler.Close()
}()
```

因为监听端口 `10808` 和入站配置全程没变，浏览器侧的 TCP 连接不受影响；
已在传输中的连接由旧出站继续服务到自然结束，新连接立刻走新节点。

`applyWinner` 里的落地分支：

| 主实例状态 | 动作 |
|---|---|
| 未运行 | 直接用该节点启动主实例 |
| 运行中且节点未变 | 什么都不做（省掉不必要的切换） |
| 运行中且节点变 | 热替换出站；失败则回退为「重启实例」 |
| 热替换成功 | `verifyOutbound` 做一次出网检查，失败只在日志里告警（不回滚） |

落地后会把当前节点的完整配置回写 `config/config.json`，
供下次开机自愈和粘性判断读取。

---

## 架构与模块

入口只保留桌面版：`main.go`（通用 bootstrap）+ `desktop_wails.go`（Wails v3 应用、窗口、托盘、单实例、桌面服务绑定）。

桌面窗口的 `Assets.Handler` 直接挂 `app.Service.WebHandler()`，页面与 `/api`
都在窗口内部同源提供；`6001` 端口使用独立的 `pacMux`，**只返回 `/pac` 文件**。
前端源码在 `frontend/`（Vue 3 + Vite），构建产物 `frontend/dist` 由 `//go:embed all:frontend/dist`
编译进 exe，运行期不再向数据目录释放页面文件。改了 `frontend/src` 后需要重新 `npm run build` 再编译 exe
（`wails3 task build` 会自动完成）。

```
xpilot/
├── main.go                 通用入口：内嵌资源释放 + 数据目录 + 日志 + 拉起业务
├── desktop_wails.go        桌面版入口：Wails v3 窗口/托盘/单实例/DesktopService 绑定
├── webview_udf.go          共用 WebView2 用户数据目录（%APPDATA%\MySuiteSharedWebView）
├── Taskfile.yml            Wails v3 任务入口：build / dev / package / test
├── build/                  Wails 构建资产
│   ├── config.yml          应用信息与 dev_mode 配置
│   ├── Taskfile.yml        测试 / vet 等通用任务
│   └── windows/            Windows 图标、info.json、manifest、NSIS 安装包模板
├── embed_test.go           内嵌资源清单与 //go:embed 的一致性校验
├── app/             业务实现
│   ├── select.go        1027 行  订阅解析、TCP 测试、xray 实测、选优、配置生成
│   ├── service.go       1220 行  常驻服务：HTTP 路由 + 调度循环 + 选点流水线编排 + 热替换落地
│   ├── report.go                 选点报告数据模型与 JSON 视图
│   ├── report_store.go           选点报告 SQLite 存储（modernc.org/sqlite）
│   ├── assets.go         180 行  内嵌资源释放与旧版文件迁移
│   ├── xraycore.go       102 行  xray-core 库的统一接入层（直接依赖 xray-core 的文件之一）
│   ├── xraylog.go        307 行  xray 日志接管
│   ├── platform_windows.go  105 行  Windows 专属：注册表 PAC、netstat/taskkill、regedit
│   ├── platform_linux.go    236 行  Linux 专属：gsettings PAC、/proc 查端口占用、无注册表时报错
│   ├── webauth.go           280 行  PAC 令牌中间件与对外监听的兜底规则（旧登录页代码保留）
│   ├── main_test.go       665 行  单元测试
│   ├── pwa_test.go        258 行  PWA 端点集成测试（清单字段、图标可达性、Content-Type、图标白名单）
│   ├── webauth_test.go    240 行  鉴权逻辑测试（令牌来源、缺失令牌时的响应、登录流程）
│   └── platform_windows_test.go  23 行  Windows 专属测试（会真实写 HKCU 注册表）
├── scripts/
│   ├── build-local.ps1   182 行  Windows 打包脚本（构建 → 部署到 app_output_dir）
│   ├── build-linux.ps1   220 行  旧 Linux server 版打包脚本（已停用：server 版已移除）
│   └── README-linux.txt   81 行  旧 Linux server 部署说明（已停用）
├── tools/
│   ├── pac_rewrite.js      把原始 gfwlist 版 pac 展开成简洁版
│   ├── pac_equiv.js        两版 pac 的等价性验证（3.3 万用例）
│   ├── bench_pac_frame.js  PAC 域名清单的渲染性能实测（Edge CDP）
│   ├── verify_console.js   控制台页面关键行为的浏览器实测（Edge CDP）
│   ├── shot.js             控制台各页面截图（Edge CDP）
│   ├── gen_icons/          PWA 图标生成器（程序化绘制 PNG，无外部素材依赖）
│   └── mktar/              tar.gz 打包器（archive/tar 直接写 Unix 权限位）
├── frontend/              Vue 3 + Vite 控制台源码
│   ├── index.html         入口页（PWA meta、SW 注册）
│   ├── vite.config.js     Vite 配置
│   └── src/
│       ├── App.vue        侧边栏菜单 + 页面壳
│       ├── store.js       共享状态、/api 访问层与 Wails 事件订阅（@wailsio/runtime）
│       ├── format.js      时间/速度/丢包率格式化
│       ├── components/    ProbeFlow.vue、Sparkline.vue
│       ├── pages/         StatusPage / ReportPage / ConfigPage / RoutePage / LogPage / PacPage / FilePage
│       └── style.css      控制台样式
└── html/
    ├── manifest.webmanifest PWA 应用清单
    ├── sw.js                Service Worker（离线外壳缓存）
    ├── icon-192.png         PWA 图标 192×192
    ├── icon-512.png         PWA 图标 512×512
    ├── icon-maskable-512.png PWA 图标 512×512（maskable，Android 自适应图标）
    ├── apple-touch-icon.png iOS 主屏图标 180×180
    ├── favicon-32.png       浏览器标签页图标 32×32
    ├── pac               简洁版 PAC 规则（域名白名单，用户文件）
    ├── pac.src           原始 gfwlist 转换产物（pac_rewrite.js 的输入）
    ├── geoip.dat         19.8 MB  xray 路由用的 IP 归属地库
    └── geosite.dat       10.5 MB  xray 路由用的域名分类库
```

### 各文件职责

**`main.go`** — 不含状态的核心函数集合，全部是纯逻辑或独立工具：

- `fetchBody` / `decodeSubscription` — 拉订阅并还原成链接列表
- `extractAddrPort` — 从 vmess/ss/ssr/vless/通用链接里抠出 `地址:端口`
- `testAndFilter` — 并发 TCP 连通测试（信号量控制并发）
- `xrayTestAll` — 实测主流程：起实例 → 延迟验证 → 下载测速
- `pickCandidates` / `saveBestAndPick` — 候选筛选与冠军评选（含 80% 粘性逻辑）
- `buildXrayConfig` — 节点链接 → xray JSON 配置（唯一权威来源）
- `killPortListeners` / `portListening` / `hideWin` — 端口占用清理与端口探测（分平台实现）
- `setRegistryPAC` / `readPacURL` — 系统代理 PAC 读写（分平台实现）

**`platform_windows.go` / `platform_linux.go`** — 只有「跟操作系统打交道」的动作按平台分开，
其余业务逻辑两个平台完全共用：

| 动作 | Windows | Linux |
|---|---|---|
| 隐藏子进程窗口 | `syscall.SysProcAttr{HideWindow}` | 空操作（Linux 没有控制台窗口） |
| 清理端口占用 | `netstat -ano` + `taskkill` | `/proc/net/tcp` + `/proc/<pid>/fd`（纯 Go，不依赖 fuser/lsof） |
| 系统代理 PAC | 写 `HKCU\...\Internet Settings\AutoConfigURL` | `gsettings set org.gnome.system.proxy mode autoconfig url` |
| 关闭自动探测 | `AutoDetect=0` | 空操作（GNOME 没有这个开关） |
| 打开注册表 | 写 LastKey 后启动 `regedit` | 返回明确错误（Linux 没有注册表） |

Linux 上没有 GNOME 桌面时（服务器 / SSH / 容器），系统代理那几步会退化成
「只打印提示、不改设置」，并提示改用 `http_proxy` / `https_proxy` 环境变量接入。

**`webauth.go`** — 控制台的访问鉴权：

- `requireToken` — PAC 令牌中间件。令牌从 Cookie / `?token=` / `X-Access-Token` 三处取，
  `/pac` 缺令牌直接返回 403
- `handleLogin` / `renderLogin` — 旧网页登录页（6001 已不提供页面，代码与测试保留）
- `isLoopbackHost` — 判断监听地址是不是只在本机可达
- `applyWebOverrides` — 环境变量覆盖 +「对外监听必须带令牌」的兜底规则
- `pacQuery` — PAC 地址的查询串：令牌 + 随机串。浏览器取 PAC 不带 Cookie，只能靠 URL 参数带令牌

**`service.go`** — 所有带状态的东西都在这里：

- `service` 结构体持有配置、运行状态、xray 实例与状态推送中心
- `listen` 注册 HTTP 路由 + `loopbackOnly` 中间件
- `selectBest` 串起完整选点流水线
- `applyWinner` / `swapMainOutbound` / `fallbackDefaultNode` 负责落地与兜底
- `loops` 常驻循环：15 秒一次健康检查 + 到期触发选点

**`xraycore.go`** — **单一接入层**。所有对 `xray-core` 包的直接依赖（`core` / `serial` / `distro` / `outbound`）
都收敛在这里，其余代码只使用这里暴露的 `xrayInstance` 类型与三个函数。
好处是升级 xray-core 版本时，只需要检查这一个文件是否需要适配。

**`assets.go`** — exe 单文件的关键：

- `releaseEmbedded` 把内嵌资源释放到数据目录。PWA 资源（manifest / sw.js / 图标）每次启动都覆盖
  （保证版本一致），`geoip.dat` / `geosite.dat` 只在缺失时写出（不覆盖用户修改）；
  `pac` 不再落盘（首次启动时导入数据库后由程序动态生成）；
  Vue 页面在 exe 内存中（`frontend/dist`），不释放到磁盘
- `migrateLegacyFiles` 把旧版本散落在 exe 目录里的运行文件迁到数据目录，
  兼容根目录 / `config/` / `html/` / `logs/` 四个历史位置

**`report.go` / `report_store.go`** — 每次选点完成后把报告数据（统计、订阅源状态、
节点明细与实测结果）转成 JSON 视图并写入 `xpilot.db` 的 `reports` 表；
桌面控制台的「选点报告」菜单读取 `/api/reports` 与 `/api/report` 渲染，不再生成 HTML 文件。

---

## 运行期文件

**exe 可以在任意位置运行**，所有运行期数据集中在用户数据目录：

```
%AppData%\xpilot\
├── xpilot.db                 用户参数、选点报告和 PAC 域名清单（SQLite，旧名 reports.db 自动迁移）
├── config\
│   ├── config.json          当前节点的完整 xray 配置，每次落地时生成，供开机自愈使用
│   └── current-node.txt     当前节点的原始分享链接（状态页二维码用）
├── html\
│   ├── manifest.webmanifest PWA 应用清单（每次启动由 exe 内嵌版本覆盖）
│   ├── sw.js                Service Worker（每次启动由 exe 内嵌版本覆盖）
│   ├── icon-*.png           PWA 图标（每次启动由 exe 内嵌版本覆盖）
│   ├── geoip.dat            IP 归属地库（缺失时自动释放，xray 路由需要）
│   └── geosite.dat          域名分类库（缺失时自动释放，xray 路由需要）
└── logs\
    ├── xpilot.log           主程序日志（程序无控制台，所有输出都在这里）
    ├── node.list.txt        TCP 测试通过的全部节点
    ├── node.best.txt        进入下载实测的候选节点
    ├── xpilot-access.log    访问日志（文本，界面取末尾 200 行）
    ├── xpilot-select.log    选点历史（每行一条 JSON，完整留存、重启不清空）
    └── xpilot-error.log     错误日志（warning 及以上，由 xpilot 接管写入）
```

> **访问日志是排查分流问题的最佳工具。** 想确认某个域名走了直连还是代理，
> 看控制台的「访问日志」标签页即可（每 3 秒自动刷新，支持按域名 / IP / 走向过滤）。
> 也可以直接看文件：
>
> ```powershell
> Get-Content "$env:AppData\xpilot\logs\xpilot-access.log" -Tail 20
> ```
>
> 日志文件名以 `xpilot-` 开头是因为**写入方是 xpilot 自己**（见下节）。
> 从旧版升级时，`xray-access.log` / `xray-error.log` 会在首次启动时**就地改名**
> 为 `xpilot-*.log`：内容保留、不合并；若新名已存在则放弃改名，绝不覆盖。

### 选点历史文件

界面上最多看 30 条，**完整历史在 `logs/xpilot-select.log`**，每行一条 JSON：

```powershell
# 看最近 5 次选点的 winner 与耗时
Get-Content "$env:AppData\xpilot\logs\xpilot-select.log" -Tail 5 |
  ConvertFrom-Json | Select-Object time, durationSec, ok, winner
```

字段与 `GET /api/config` 的 `history[]` 完全一致（`time` / `ok` / `winner` /
`durationSec` / `metrics` / `error`）。**这是追加文件，只增不裁剪**，想清空就直接删。

### 日志为什么由 xpilot 接管

xray 的日志 handler 是**进程级全局单例**，而 `app/log` 在**每个实例创建时都会
`RegisterHandler` 把全局 handler 抢走**。更麻烦的是实例 `Close()` 会把
`active` 置 false —— 于是那个 handler **留在全局、但吞掉所有日志**。

xpilot 的选点流程每次都要建销一批实测实例，所以如果不处理，
**日志会在选点那一刻永久断掉**，而代理完全正常、毫无异样，极难察觉。

修法：xpilot 自己实现 `log.Handler`（`xraylog.go`）且**永不关闭**，
在实例创建 / 销毁 / 出站热替换三处调用 `reclaimXrayLogs()` 把接管权夺回来；
同时 xray 侧 access / error 都配成 `"none"`，避免两处写入打架导致行重复。
`TestLogSurvivesInstanceChurn` 是这个行为的回归测试 —— 把 `reclaimXrayLogs()`
置空它就会失败，说明它盯的是真因而非巧合。

### 日志行的两处归一化（看着像 bug 的正常现象）

原始日志行形如：

```
2026/09/20 14:45:29.187247 from 127.0.0.1:13475 accepted //github.githubassets.com:443 [mixed-in >> proxy]
```

解析后界面上显示为 `github.githubassets.com:443` + `proxy`。两处归一化都必要：

- **目标里的 `//` 与 `tcp:`** —— xray 目标字段是 `网络类型:地址:端口`。**开启嗅探后**
  真实域名从 TLS SNI / HTTP Host 还原出来，此前的网络类型位置留空，
  于是写成 `//host:port`。同一份日志里三种形态混着出现：
  `tcp:github.com:443`、`//collector.github.com:443`、`127.0.0.1:7124`。
  而页面只关心「访问了哪个地址」，网络类型从端口就能看出 ——
  所以前缀一律剥掉，整列统一成 `host:port`（`stripNetType`）。
  来源列同理：几乎每行都带 `tcp:`，冗长且无排查价值，还会把列挤爆导致排版重叠。
- **走向里的 `>>`** —— 方括号里是完整链路 `入站 >> 出站`，部分版本写作 `->`。
  页面只关心最终命中的出站，所以取最后一个分隔符之后的部分（`cleanDetour`）。
  早期只识别 `->`，遇到 `>>` 就把整串透传，把右侧徽标撑成两行。

`TestParseAccessLinesRealFormat` 用本机真实日志形态钉住这三条。

`geoip.dat` / `geosite.dat` 缺失时主实例会起不来（路由规则需要它们），
所以启动时会检查并在日志里大声告警。

---

## 配置项

参数保存到 `%AppData%\xpilot\xpilot.db` 的 `settings` 表。每个参数占一行，`key` 是下表中的参数名，`value` 保存对应值。字符串直接存储，布尔值使用 `true` 或 `false`，订阅地址用 JSON 数组表示。升级时自动迁移旧版单行参数表。如果数据库还没有参数，程序会导入旧版 `config/xpilot.json`，写入成功后删除旧文件。

**数字字段受两级校验**：前端（即时提示 + HTML5 原生 `min`/`max`/`required`）
与后端（`validateConfig`，校验接口输入）。两处范围定义必须同步——
后端常量在 `service.go` 的 `cfgXxxMin/Max`，前端在 `frontend/src/pages/ConfigPage.vue` 的 `FIELDS`。

| 键 | 含义 | 默认值 | 允许范围 | 说明 |
|---|---|---|---|---|
| `proto` | 协议过滤 | `"vless"` | vless / all | 选择「全部」时不按协议过滤 |
| `country` | 限定国家 | `"all"` | `all` / `us` / `jp` | `all`=全部；`us`/`jp` 在获取订阅节点后过滤：优先按节点名称中的国旗、国家名、城市名判断；名称判断不出时解析服务器域名为 IP 并查询本地 `geoip.dat` 归属国家；名称已明确标注其它国家的节点不会被 IP 误判。其余在 TCP 与 xray 实测前移除 |
| `subscribeURLs` | 订阅地址 | `[]` | — | 每行一个，支持多订阅 |
| `defaultNodeLink` | 默认节点链接 | `""` | — | 所有节点失败时的兜底节点 |
| `top` | 下载实测候选数 | `5` | 1 ~ 50 | 延迟排名前 N 个进入下载测速 |
| `downloadSizeMB` | 单节点下载上限 | `10` | 1 ~ 1024 | 测试文件下载多少 MB 后停止 |
| `downloadTimeoutSec` | 单节点下载超时 | `60` | 5 ~ 1800 | 单位秒 |
| `maxLatencyMs` | 延迟验证超时 | `1000` | 100 ~ 60000 | 单次探测超时，超时算失败 |
| `selectIntervalMin` | 自动选点间隔 | `60` | 5 ~ 1440 | 单位分钟 |
| `serverURL` | 下载测速地址 | GitHub 的 FFmpeg 构建包 | — | 建议用大文件，能真实体现带宽 |
| `latencyURL` | 延迟探测地址 | `https://github.com/robots.txt` | — | **决定按哪条线路排名**，见下方说明 |
| `workers` | TCP 测试并发数 | `10` | 1 ~ 200 | ⚠️ 不允许为 0 |
| `tcpTest` | 启用 TCP 连通测试 | `true` | — | 关闭后所有节点直接进入 xray 实测 |
| `webListen` | 控制台监听地址 | `"127.0.0.1"` | 仅本机 / 允许外网访问 | `0.0.0.0` = 允许外网访问，**改后需重启** |

> 环境变量 `XPILOT_WEB_LISTEN` 和 `XPILOT_WEB_TOKEN` 可覆盖 PAC 监听地址与令牌，仅对本次运行生效。

### 关于 `workers` 的硬约束

`workers` **绝不能为 0**。`testAndFilter` 内部用 `make(chan struct{}, workers)` 做信号量，
容量为 0 的无缓冲 channel 会让写入操作永久阻塞，整个选点流程死锁。
负数则会让 `make` 直接 panic。后端 `validateConfig` 会在保存时拦下这两种情况。

### 关于 `latencyURL` 的选择

延迟探测的目标**必须是国内无法直连的站点**。默认用 `github.com` 而不是 `gstatic.com`，原因是：

`gstatic.com` 在国内有 Google 的边缘节点（`203.208.x.x` 段），直连也能返回 204，
而 `203.208.x.x` 在 geoip 库里**属于中国 IP**——会被路由规则判成直连，绕过节点，
造成节点「假通过」。用 `github.com` 则不存在这个问题，而且延迟排名直接对准最关心的 GitHub 体验。

### 端口（写死，不可配置）

| 端口 | 用途 |
|---|---|
| `10808` | 主实例的 mixed 入站（socks5 + http 同端口），监听 `0.0.0.0`，局域网可接入 |
| `6001` | PAC 文件服务（仅 `/pac`） |

**这两个端口故意不做成可配置项**：PAC 文件和系统注册表里的地址都与之绑定，
开放修改只会让用户改出一个「代理指向空端口」的状态。同理，`6001` 被占用时
程序直接 `os.Exit(1)` 退出——这同时兼作**单实例锁**（第二个实例必然撞端口）。

---

## HTTP 接口

### `6001` 端口（仅 PAC）

`6001` 监听 `webListen` 指定的地址（默认 `127.0.0.1:6001`），路由表里**只有 `/pac`**；
访问 `/`、`/api/*`、PWA 资源等一律 404。监听回环时另有 `loopbackOnly` 中间件：
非回环来源的请求返回 403；对外监听时由 `requireToken` 校验令牌（`/pac` 未带正确令牌直接 403）。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/pac` | 返回 PAC 规则文件，`Content-Type: application/x-ns-proxy-autoconfig` |

### 桌面窗口内部路由（Wails 资产处理器）

以下接口由 `app.Service.WebHandler()` 提供，只挂在桌面窗口的 Wails 资产处理器上，
**不监听网络端口**，浏览器无法通过 6001 访问：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/` | Vue 控制台入口页（内嵌在 exe 的 `frontend/dist/index.html`）。无扩展名的路径回落入口页 |
| GET | `/assets/*` | Vite 构建产物（带内容哈希的 JS/CSS），长缓存 `immutable`；缺失时 404 |
| GET | `/api/config` | 参数与状态快照：`cfg` / `defaults` / `running` / `stage` / `lastRun` / `history` / `pacURL` / `nextRun` / `currentAddr` / `currentLink` |
| POST | `/api/config` | 保存参数。请求体是应用了部分更新的配置对象，保存前过 `validateConfig` |
| POST | `/api/run` | 立即选点。已在运行中返回 `{"ok":false,"error":"选点正在进行中"}` |
| POST | `/api/default-node` | 直接应用 `defaultNodeLink`，跳过选点（手动应急用） |
| POST | `/api/pac-domain` | 将 `domain` 添加到 PAC 并刷新系统代理 |
| POST | `/api/pac-refresh` | 重写注册表 PAC（带新随机串），让手改过的 PAC 立即生效 |
| POST | `/api/open-regedit` | 启动注册表编辑器并定位到系统代理所在项 |
| GET | `/api/access-log` | 访问日志文件末尾的解析结果，**最多 200 条**、新记录在前 |
| GET | `/api/reports` | 选点报告摘要列表（最多 100 条，新记录在前） |
| GET | `/api/report?id=` | 单份选点报告完整数据；不带 `id` 时取最新一份 |
| GET | `/api/file?name=` | 读取配置文件内容。`name` 只接受白名单：`pac` / `xray` |
| GET | `/manifest.webmanifest` | PWA 应用清单，`Content-Type: application/manifest+json` |
| GET | `/sw.js` | Service Worker 脚本。`Cache-Control: no-cache`（每次回源校验，否则版本更新推不下去）、`Service-Worker-Allowed: /` |
| GET | `/icons/*` | PWA 图标（PNG）。**只放行白名单里的 5 个文件名**（`icon-192` / `icon-512` / `icon-maskable-512` / `apple-touch-icon` / `favicon-32`），其余一律 404 —— 不能让这个路径变成第二个 `html/` 目录入口 |

### 状态刷新（Wails 原生事件）

桌面版通过 Wails v3 原生事件把服务端变化推给前端（Go 侧 `app.Event.Emit`，前端用
`@wailsio/runtime` 的 `Events.On` 监听），不使用 SSE 也不做定时轮询：

| 事件 | 触发时机 | 前端动作 |
|---|---|---|
| `xpilot:event` | 选点阶段变化 / 选点完成 / 应用默认节点完成 | `stage` 直接更新阶段文字；`done` 拉取一次 `/api/config` 快照 |
| `xpilot:access-log` | 有新访问日志（`xraylog` 写入后 200ms 合并） | 访问日志页拉取一次 `/api/access-log` 快照 |
| `xpilot:report` | 新报告写入 SQLite 后 | 选点报告页刷新列表并展示最新报告 |

初始加载、窗口重新显示和获得焦点时各请求一次 `GET /api/config` 校准状态。

（Wails v3 在 Windows 上的资产响应会先整体缓冲到请求结束才交给 WebView2，
SSE 长连接无法送达页面，所以实时更新使用 Wails 原生事件而非 `EventSource`。）

### 按钮的「乐观置灰」

`/api/run` 与 `/api/default-node` 这两个会启动后台任务的接口，
后端都在**写 HTTP 响应之前**就同步置位 `running = true`（微秒级操作），
所以前端点击后直接本地置灰、不等网络往返——更准，也堵住了「没变灰 → 以为没点上 → 连点」的窗口。

只有请求被拒（如返回 `ok:false` 的「选点正在进行中」）时才复原按钮并弹提示。
`act()` 里不再有 `setTimeout(refresh, 500)` 那种硬等——请求返回即拉快照对齐。

### 选点历史

「运行状态」页的**选点详情**是一个只追加的历史列表：

- **首行固定是「待执行时间」**，由 `lastRun.Time + SelectIntervalMin` 算出，不是历史记录；
  选点进行中时该行改为显示当前阶段（如「选点进行中：下载测速中」）。
- **其下是历史记录**，倒序排列（最新在上），格式为 `时间，耗时 N 秒，节点名（地址，延迟，速度）`。
  失败记录显示为 `时间，耗时 N 秒，失败：<原因>` 并标红。
- **只在选点完成后追加一条**。刷新页面、查看日志、切换标签页都不会改动它——
  后端只在追加历史时写 `s.history`，其余时候只读。
- **界面最多显示 `HistoryLimit = 100` 条**（2026-09-20 由 50 上调）。列表本身倒序，
  最新记录天然在顶部，所以不需要额外的滚动定位——这也是那个「自动滚到最新」开关
  被删掉的原因：它想解决的问题根本不存在（2026-09-20 移除）。
- 服务端有两份数据，别混为一谈：
  - **内存 `history []runInfo`** —— 只是「给界面看的窗口」，`appendHistory` 保留最近
    `HistoryLimit` 条，超出后从最早的开始丢，**进程重启即清空**。上限只是防止长时间
    运行时内存无限增长。
  - **`logs/xpilot-select.log`** —— 完整历史，每条选点**追加一行 JSON**（`appendSelectLog`），
    只追加、不轮转、不裁剪，重启后仍可查。（2026-09-20 变更：此前要求纯内存不落盘。）
- `appendSelectLog` 的调用位置**在 `s.mu.Unlock()` 之后**——磁盘 IO 不该阻塞整个服务；
  写失败只往 stderr 打一行，不影响选点流程本身。
- `GET /api/config` 的 `history` 字段返回一份**副本**（`copy` 到新切片），
  避免在锁外序列化时与并发的 `append` 竞争底层数组。

### 当前节点卡片

「运行状态」页第一张卡片显示当前生效的节点，数据来自 `GET /api/config` 的 `current` 字段
（后端从最近一条带实测指标的历史里挑出；历史为空时退回 `lastRun`）：

- **节点名 + 地址**；
- **延迟**（`latencyMs`，按 <150ms 绿 / <300ms 橙 / 其余红着色）；
- **下载速度**（`speedBps`，`fmtSpeed` 转成 B/s ~ GB/s 的可读文本）；
- **延迟趋势迷你图**：纯手绘内联 SVG（不引图表库），取历史里带有效延迟的最多 30 个点画折线 + 面积填充，
  并标注「N 次 · 较首次 ↑/↓ X ms ｜ min~max ms」。

默认节点不做实测，所以延迟/速度为空，显示 `—` 而不是 `0`。

### 后端失联提示

桌面控制台是**常驻**的，而后端可能被关掉或出现异常。
这时页面上的数据会停在最后一刻，如果不做处理，用户分不清「程序挂了」还是「操作没生效」。

处理方式是在页面顶部显示一条红色横幅：

- `refresh()` 里对 `/api/config` 的响应做 `resp.ok` 检查（不只是 catch 网络异常），
  非 2xx 也判为失联；
- `act()` 里 `fetch` 抛错（`TypeError: Failed to fetch`）时**除了弹窗提示，还会点亮横幅**，
  并把提示文案换成「连不上后端，进程可能已退出」而不是把裸错误抛给用户；
- 恢复时由 `refresh()` 成功分支里的 `setOffline(false)` 自动收起横幅，
  不需要刷新页面——点「重试」按钮即可。

区分两类失败很重要：**HTTP 200 + `ok:false`** 是后端正常但拒绝了操作（如「选点正在进行中」），
**不发横幅**；**`fetch` 抛错**才是失联，**发横幅**。两者都会弹 `alert`，但含义不同。

### PAC 随机串机制

`setRegistryPAC` 每次写入 `AutoConfigURL` 都会附加一个新的 12 位随机十六进制参数：

```
http://127.0.0.1:6001/pac?eaf86e4dc923
```

**URL 变化强制浏览器重新拉取 PAC**，否则浏览器会一直用缓存里的旧规则。
所以在控制台增删域名之后，点一下「刷新 PAC」，新规则立刻生效——
不点的话，最迟下一轮选点也会自动带上新随机串。

写入后通过 `wininet.dll` 的 `InternetSetOptionW` 广播 `INTERNET_OPTION_SETTINGS_CHANGED`（39）
和 `INTERNET_OPTION_REFRESH`（37），通知系统立即应用。

---

## 控制台使用说明

桌面窗口的控制台共七个页面（左侧菜单切换）：

| 标签页 | 内容 |
|---|---|
| **运行状态** | 当前节点卡片（节点名/地址 + 延迟 + 下载速度 + 延迟趋势迷你图 + **当前节点二维码**，手机 v2rayNG 直接扫码导入当前节点）、选点状态与阶段、**选点历史列表**（首行固定为待执行时间，其下倒序，**最多 30 条**）、「立即选点」「应用默认节点」按钮 |
| **选点报告** | 从 SQLite 读取的历次选点报告：可下拉切换历史记录，展示最终节点、统计卡片、订阅源、延迟 / 下载速度对比和节点明细 |
| **参数设置** | 全部配置项的表单，灰字显示默认值与允许范围，保存后下一次选点生效 |
| **路由规则** | 两级分流概览（PAC 与 xray 规则，详细说明折叠显示） |
| **访问日志** | `logs/xpilot-access.log` 末尾最多 **200** 条记录（上限在后端常量 `logMaxLines`，收到 `xpilot:access-log` 事件后刷新快照，支持按域名 / IP / 走向过滤）。有截断时统计行会显示「最近 200 条 · 更早记录未显示」，搜索也只在这 200 条内进行 |
| **PAC 规则** | `xpilot.db` 的 `pac_domains` 表里的**域名清单**（按添加顺序）。注释与 `FindProxyForURL` / `matchAny` 函数体不显示；卡片右上角有搜索框，输入即过滤并高亮命中片段（前端内存筛选，无网络往返）。**单次最多渲染 200 条**，超出部分提示「继续输入缩小范围」，避免长文本重排导致的输入卡顿 |
| **xray 配置** | `config/config.json` 内容（JSON 自动格式化） |

顶部栏按钮：

- **刷新 PAC** — 强制浏览器重新拉取 PAC 规则
- **注册表** — 定位到系统代理所在的注册表项

> 原「关闭代理」按钮已移除：退出程序统一走托盘菜单的「退出 xpilot」，
> 退出时会清除系统 PAC、停止内嵌 xray。

---

## PWA 资源（仅桌面窗口内部）

浏览器通过 `6001` 安装 PWA / 打开网页控制台的入口已取消：`6001` 只提供 `/pac`。
控制台只在桌面窗口内使用，`frontend/dist` 内嵌进 exe；manifest / `sw.js` / 图标仍随 exe 内嵌，
由桌面窗口的 `WebHandler` 提供，`sw.js` 保留 `/assets/*` 的离线外壳缓存逻辑。

> 改动预缓存资源（图标、manifest、控制台外壳）时，记得把 `html/sw.js` 里的 `CACHE` 版本号 +1。

### 图标是怎么来的

图标是**程序化绘制**的，不含任何外部素材：

```powershell
go run ./tools/gen_icons   # 重新生成 html/icon-*.png
```

`tools/gen_icons/main.go` 用 `image/png` 手写了一个抗锯齿光栅器，
画出「深蓝渐变圆角方块 + 白色纸飞机」。这样换机器、换 Go 版本都能复现出同样的字节，
也不用往仓库里塞二进制设计稿。改配色或形状只需改那个文件里的常量。

---

## 构建与打包

### 前置条件

- Go 1.27 或更高
- Node.js / npm（构建 Vue 控制台：`frontend/` → `frontend/dist`）
- Wails v3 CLI（`wails3`；桌面版构建与图标/清单资源生成需要）
- Windows 桌面版依赖 WebView2 Runtime（Win10/11 一般已自带，安装包会带 bootstrapper）

### Wails v3 桌面版（推荐）

```powershell
wails3 task build        # 构建 build\bin\xpilot.exe（先构建 Vue 前端，再带图标/清单/版本资源编译）
wails3 task dev          # 开发模式：改 Go / Vue 前端源码自动重建并重启窗口
wails3 task package      # 生成 NSIS 安装包（需要 makensis）
wails3 task test         # 全部单元测试
```

- 任务定义在 `Taskfile.yml`，Windows 细节在 `build\windows\Taskfile.yml`。
- `windows:build` 的依赖 `common:build:frontend` 先在 `frontend/` 执行 `npm install` + `npm run build`，
  再用 `wails3 generate syso` 生成图标/清单/版本资源，最后 `go build -tags production` 把 `frontend/dist` 内嵌进 exe。
- 只改前端时也可以手动 `cd frontend; npm run build`，然后重新编译 exe。
- 应用信息、图标与开发模式配置在 `build\config.yml`；改 `info` 后执行
  `wails3 task common:update:build-assets` 重新生成构建资产。
- 桌面版入口是 `main.go` + `desktop_wails.go`。

### Windows 一键打包（推荐）

```powershell
pwsh -File scripts/build-local.ps1
```

`build-local.ps1` 把「构建 → 部署」串成一条流水线：

1. **准备环境**：自动把常见的 Go 安装目录补进 PATH。
2. **构建**：优先 `wails3 task windows:build`（生成 syso 后 `go build -tags production`）；
   未安装 wails3 时回退到纯 `go build -tags production -H windowsgui`（回退路径会先用 npm 构建 `frontend/dist`，
   没有 npm 且产物缺失时报错提示）。产物落在 `build\bin\`。
3. **部署**：拷贝到 `%app_output_dir%`（默认 `D:\app_mgr\my`），拷贝前先 `Stop-Process`
   同名进程，避免文件被占用导致 `Access is denied`。

常用参数：`-NoDeploy`（只打包不部署）、`-Clean`（先清空输出目录）、
`-DeployDir D:\xxx`（自定义部署目录）、`-OutputDir dist`、`-DryRun`（只预览）。

> 早先的根目录 `build.ps1`（停进程 → 构建 → 替换 → 起进程）已并入
> `scripts/build-local.ps1`，不再单独维护。

### 手动构建

```powershell
# 先把 Vue 前端构建到 frontend/dist（main.go 通过 //go:embed all:frontend/dist 内嵌它）
cd frontend; npm install; npm run build; cd ..

# 开发构建（带控制台输出，方便调试）
go build -o xpilot-dev.exe .

# 发布构建（Wails 桌面版，无控制台窗口、去符号、去路径）
go build -tags production -trimpath -ldflags "-s -w -H=windowsgui" -o xpilot.exe .
```

### 关于编译参数

| 参数 | 作用 |
|---|---|
| `-trimpath` | 去掉二进制里的本地绝对路径，让构建可复现 |
| `-ldflags "-s -w"` | 去掉符号表与调试信息，体积能小几 MB |
| `-H=windowsgui` | 标记为 GUI 子系统程序，运行时不弹控制台窗口（仅 Windows） |
| `-tags production` | Wails v3 生产模式（关闭 devtools/调试输出），桌面版发布构建使用 |

### 注意

- 构建产物约 **60 MB**——绝大部分是内嵌的 `geoip.dat`（19.8 MB）+ `geosite.dat`（10.5 MB）+ xray-core 全部
  协议模块。
- exe 运行时如果被占用，`go build` 会报 `Access is denied`。
  手动构建时先退出正在运行的 xpilot；用 `build-local.ps1` 则它已代为处理。
- `html/` 下的 PWA 资源（`manifest.webmanifest` / `sw.js` / 5 个图标）在构建时必须齐全，
  否则 `//go:embed` 会编译失败。缺了就跑 `go run ./tools/gen_icons` 重新生成图标。
  `html/` 下的其余文件（`pac` / `geoip.dat` / `geosite.dat`）同样必须齐全，
  `pac` 若确实没有，会把内置模板释放出去。
- `frontend/dist/index.html` 及其引用的哈希资源在构建时必须齐全（`//go:embed all:frontend/dist`），
  否则 `go build` 直接失败；`go test ./...` 也会校验入口页引用的 `/assets/*` 是否都在内嵌产物里。
- 业务代码保持平台分层：`app/platform_windows.go`（注册表 PAC、`netstat`/`taskkill`、`regedit`）与
  `app/platform_linux.go`（gsettings PAC、`/proc` 查端口占用、无注册表时的明确报错）；
  当前发行形态只提供 Windows 桌面版，Linux 相关文件仅保留代码层兼容。

---

## 测试

```powershell
go test -v ./...          # 全部测试
go test -short ./...      # 跳过有副作用的测试
go vet ./                 # 静态检查
gofmt -l .                # 检查格式
```

### 测试清单

| 测试 | 覆盖内容 |
|---|---|
| `TestReportStoredInSQLite` | 用假数据写入报告数据库，验证报告 JSON 视图与 SQLite 读写（摘要 / 详情 / 节点数据） |
| `TestReportsAPI` | 桌面窗口的 `/api/reports` 与 `/api/report`：报告列表、详情、不存在的 id |
| `TestRegistryPAC` | 真实读写 `HKCU` 注册表，验证 PAC 地址拼接与旧随机串剥离（**仅 Windows**，放在 `platform_windows_test.go` 里） |
| `TestIsLoopbackHost` | 回环地址判定：哪些监听地址算"只在本机"，哪些算对外开放 |
| `TestApplyWebOverridesAutoToken` | 环境变量覆盖；对外监听却没配令牌时必须自动补一个，不允许裸奔 |
| `TestRequireToken` | 令牌从 Cookie / URL 参数 / 请求头三个口子进；缺令牌时页面跳登录、API 返 401 |
| `TestHandleLogin` | 登录页表单、正确/错误令牌、`next` 只允许站内相对路径（防开放重定向） |
| `TestPacQuery` | PAC 地址必须带上令牌（浏览器取 PAC 不带 Cookie）与随机参数 |
| `TestXrayTestAllFakeNodes` | 用假节点跑通 `xrayTestAll` 全流程：实例创建、验证失败路径、实例回收。不依赖外网 |
| `TestParseAccessLines` | 访问日志解析：`->` 与 `>>` 两种箭号、`tcp:` 前缀、嗅探出的 `//域名`、rejected、无 detour、无法识别的行跳过 |
| `TestTailFile` | 文件末尾读取：正常读全、超限截尾并丢弃半行、文件不存在报错 |
| `TestHandleAccessLogLimit` | 访问日志接口的返回上限：只留末尾 `logMaxLines` 条、最新在前、超出时置 `truncated`、少量行不截断、文件缺失返回空列表 |
| `TestAppendHistoryLimit` | 选点历史内存窗口：写 `HistoryLimit+30` 条后只保留最近 `HistoryLimit` 条、末条最新、首条为窗口起点 |
| `TestAppendSelectLog` | 选点历史落盘：写 `HistoryLimit+20` 条后 `logs/xpilot-select.log` 有**全部**行（不受内存上限约束），每行均为合法 JSON 且 `error` / `metrics` 字段完整 |
| `TestMigrateAndRelease` | 旧文件迁移（根目录 / `config/` / `html/` / `logs/` 四个历史位置）+ 内嵌资源释放（PWA 资源每次覆盖，`pac` / geo 资产仅缺失时写；Vue 页面不释放 `console.html`） |
| `TestFrontendEmbedded` | `frontend/dist/index.html` 已内嵌，且入口页引用的 `/assets/*` 哈希资源都在内嵌产物里 |
| `TestWebHandlerServesVueAndPWA` | 同源 `WebHandler`：Vue 入口、SPA 回落、哈希资源、PWA 清单与图标，缺失资源 404 |
| `TestAccessLogSnapshot` | 访问日志页事件触发的 `/api/access-log`：返回解析后的末尾记录且新纪录在前 |
| `TestPACOnlyRoutes` | 6001 的 `pacMux` 只提供 `/pac`，页面、`/api/config`、PWA 清单均 404 |
| `TestPWAManifest` | PWA 清单：`start_url` / `scope` 为根路径、`display=standalone`、主题色齐全、192 与 512 两种图标齐备 |
| `TestPWAManifestIconsAreReachable` | 清单里声明的每个图标都能真的取到（清单与磁盘对不上是最常见的坑） |
| `TestPWAServiceWorker` | SW 端点：状态码、`Content-Type`、`Cache-Control: no-cache`、`Service-Worker-Allowed: /`，且脚本里显式绕开了 `/api/`（实时数据不能被缓存接管） |
| `TestPWAIcons` | 五个图标的响应码、`Content-Type`，以及解码后的实际像素尺寸 |
| `TestPWAIconWhitelist` | `/icons/` 只放行白名单文件名，非图标文件一律 404 |
| `TestPWAConsoleReferences` | Vue 入口页里 manifest 链接、`sw.js` 注册代码、主题色与 iOS meta 都到位 |

### ⚠️ `TestRegistryPAC` 的副作用

这个测试会**真实修改** `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings\AutoConfigURL`，
把系统代理指向 `http://127.0.0.1:6001/pac?<随机串>`。

- 如果 xpilot 正在运行，这不会造成问题（本来就是它该有的值）
- 如果在没运行 xpilot 的机器上跑测试，跑完系统代理会指向一个不存在的 PAC 服务
- 另外，沙箱环境如果拦了 `reg.exe`，这个测试会失败（`AutoConfigURL 读回 ""`）——属于环境限制，不是代码问题

建议在 CI 或非开发环境用 `-short` 跳过，或者后续把这个测试重构为可注入的注册表接口。

---

## 关键设计决策

这一节记录几个**看起来可以更简单、但故意做成现在这样**的地方，避免后来者（包括未来的自己）误改。

### 1. `domainStrategy: AsIs`，而不是 `IPIfNonMatch`

路由规则用的是 `AsIs`——域名连接只按域名规则匹配，不做本地 DNS 解析。

**不用 `IPIfNonMatch` 的原因**：它需要先解析域名再匹配 IP 规则。而国内 ISP 的 DNS
对被墙域名会返回污染地址（例如谷歌的 `203.208.x.x`），这些假 IP 在 `geoip` 库里**属于中国**——
于是国外站点会被「国内 IP → 直连」规则误判为直连，结果就是打不开。

`AsIs` 下未命中域名规则的域名会把域名原样交给出站，由节点服务器负责解析，
既不误判也更快（少一次本地 DNS 往返）。

### 2. 延迟探测用 `github.com`，不用 `gstatic.com`

理由同上：`gstatic.com` 在国内有 Google 边缘节点，直连也能 204，会造成节点「假通过」。
`verifyOutbound` 用 `www.google.com/generate_204` 也是同一个考虑（国内无边缘节点，必然走代理）。

### 3. 每 IP 只占一个候选名额

机场常在一台服务器上开十几个端口。若按纯延迟排序挑候选，名单容易被同一台机器包揽。
`pickCandidates` 按 IP 去重，保证候选来自不同的物理服务器。

同时，**正在使用的节点强制入围**——即使它延迟排名靠后，也要让它和新挑战者同场实测，
避免「没实测过就被换掉」。

### 4. 80% 粘性阈值

`saveBestAndPick` 里，如果当前节点速度达到最优节点的 80%，就保持不动。

**理由**：速度在 80%~100% 之间的节点之间来回切换，用户体验几乎没有差别，
但每次切换都有成本（热替换、连接重建、TLS 握手）。粘性策略把无意义的抖动消掉。

### 5. 端口写死不做成配置项

`10808`（代理）与 `6001`（仅 PAC）在代码里是常量。这不是偷懒——
PAC 文件内容、注册表 `AutoConfigURL`、用户浏览器配置全都与这两个端口绑定，
开放修改只会让用户有能力把自己搞成一个「代理指向空端口」的状态。
`6001` 被占用时直接退出，同时兼作单实例锁。

### 6. `xraycore.go` 作为单一接入层

全项目只有 `xraycore.go` 直接 `import` `xray-core`。
其余代码操作的是 `xrayInstance` 包装类型。这样升级 xray-core 版本时，
编译报错会集中在这一个文件里，改一个地方就够。

### 7. 实测与生产共用 `buildXrayConfig`

测速实例和运行实例用同一个函数生成配置，只靠 `withRouting` 参数区分。
保证「测出来的速度」就是「用起来的速度」——如果两份配置生成逻辑分开维护，
很容易出现测速走的路由和实际不一样的情况。

### 8. 配置校验只做「保存时拦截」，不做「启动时拦截」

`loadConfig` **不**调用 `validateConfig`。配置文件被改坏时，宁可带着可疑参数跑起来，
让用户能在网页上看到实际值并改回，也不要因为一个参数不合法就拒绝启动
（那样用户只能手改文件，更麻烦）。

非法值会在下一次保存时被后端拒绝，控制台的「参数设置」页也会显示当前实际值。

### 9. `hideWin` 给所有子进程加隐藏窗口标志

xpilot 是无控制台的后台程序。不加 `CREATE_NO_WINDOW`（`0x08000000`）的话，
每次它调用 `reg` / `netstat` / `taskkill` 都会**弹出一个黑色控制台窗口**——
在 PAC 刷新这种会被频繁触发的路径上，那画面相当难看。

---

## 已知限制与注意事项

### 功能限制

- 选择「全部」会保留所有协议的订阅链接。实测和应用节点支持 VLESS、VMess、Trojan 和不带插件的 Shadowsocks 常见链接，无法构建的节点会在报告中标明原因。
- **只支持 Windows**。依赖 `wininet.dll`、`HKCU` 注册表、`netstat` / `taskkill` / `reg`。
- **代理端口对局域网开放，PAC 端口默认只监听本机**。主实例的 mixed 入站监听 `0.0.0.0:10808`，
  同网段设备可把它当代理用（见「局域网手机接入」）；`6001` 默认绑 `127.0.0.1`，
  要共享 PAC 需开启局域网 PAC 或显式对外监听。
- **浏览器网页控制台 / PWA 入口已取消**。`6001` 只提供 `/pac` 文件，控制台只在桌面窗口内使用。
- **控制台无独立鉴权**。桌面窗口内部路由不经过令牌校验，任何能操作本机的进程都能修改参数；
  对外暴露的 `6001` 只提供 PAC，应保证令牌校验生效。
- **`10808` 同样没有鉴权**。它现在监听 `0.0.0.0`，同网段任何设备都能借用你的节点
  （包括拿它去刷量、挖矿）。当众 Wi-Fi 场景下，要么给入站加账号密码，
  要么用防火墙规则把来源限制到自己的网段。
- **访问日志不设保留上限，会持续增长**。按用户要求「一直存」，没有清理逻辑。
  重度使用（比如开着视频流）每天几万条是正常的，单条约 100 字节，
  一年量级在几十到几百 MB ——对现代硬盘不算什么，但心里要有数。
  想瘦身就直接删掉 `logs/xpilot-access.log`，程序下次写入时会重新建。
- **选点历史文件也不轮转**。`logs/xpilot-select.log` 每条选点一行（约 350 字节），
  按 60 分钟间隔算一年也就 5 MB 上下，量级远小于访问日志，同样没有清理逻辑。
  注意：**删掉它不会重建空的也不会报错**，但界面上的历史仍然来自内存、不受影响。

### 运行注意

- **端口冲突即退出**。`6001` 被其他程序占用时进程直接退出，日志里会写明原因。
  排查：`netstat -ano | findstr :6001`。
- **首次运行会在注册表写入 PAC 配置**。这是程序的核心工作机制（系统代理 PAC 模式），
  不是可选行为。如果不想让它改注册表，需要在 PAC 系统层面另找方案。
- **`geoip.dat` / `geosite.dat` 丢失会导致主实例起不来**。它们在 `html/` 下，
  若被误删，重新运行 exe 会自动释放（因为内嵌了）。
- **控制台页面已改为 Vue**（`frontend/` → `frontend/dist` 内嵌进 exe），旧版数据目录里的 `html/console.html`
  不再使用也不会被释放；改了 `frontend/src` 后要重新 `npm run build` 并重新编译 exe 才会生效。
- **不要手改 `config/config.json`**。它是每次选点落地时自动生成的产物，
  你的修改会在下次选点时被覆盖。要改路由规则请改 `buildXrayConfig`。

### 代码层面待改进项

这些是在代码评审中确认过、但尚未处理的问题，记录在此以免遗忘：

1. **`TestRegistryPAC` 有真实副作用**（见[测试](#测试)一节），建议用 `-short` 跳过或重构为可注入接口。

> 已修复：**访问日志的走向着色在部分情况下失效**。
> 两处原因：① 不同 xray 版本写入的 `->` 与 `>>` 两种箭号，正则原先只认前者，
> 导致整串 `mixed-in >> proxy` 落到前端 `OUTCLS` 映射不上，显示成灰色「未知」；
> ② `rejected` 行覆盖 `out` 字段同样映射不上。
> 现解析改为按**最后一个 `>`** 切分（两种箭号通吃），并顺带剥掉
> `from` / 目标上的 `tcp:` `udp:` 协议前缀与嗅探成功时的 `//` 前缀。

> 已修复：`handleDefaultNode` 的数据竞争。原先 `s.running = true` 放在 goroutine 内部，
> HTTP 响应会先于置位发出，前端拉快照仍看到「空闲」→ 按钮不置灰 → 用户以为没点上而连点 →
> 两次请求都通过 `running` 检查并发触发 `applyWinner`。
> 现已对齐 `startSelection` 的时序（同步置位 + 推 `stage` 事件），
> 前端同时改为**乐观置灰**并去掉了 `act()` 里硬等的 500ms。

---

## 附：常见问题排查

**Q: 桌面窗口打不开 / 白屏？**
检查 `%AppData%\xpilot\logs\xpilot.log` 里有没有 `PAC 服务启动失败`。
多半是 `6001` 被占用（可能 xpilot 已经在跑了）；若窗口内显示「连不上后端」横幅，
说明桌面进程的内部接口没有响应。

**Q: 选点一直失败？**
看日志里的具体阶段：
- `未配置订阅地址` → 去参数设置页填订阅
- `没有获取到任何节点（N 个订阅失败）` → 订阅地址失效或被墙，用浏览器验证一下订阅 URL 能否访问
- `所有节点均无法连通` → 关掉 `tcpTest` 试试（可能本机网络环境问题）
- `没有任何节点通过 xray 实测` → 节点全部协议验证失败，检查 `proto` 过滤设置是否过严

**Q: 选点成功了但上不了外网？**
1. 看控制台「访问日志」页，确认目标域名命中的是 `proxy` 还是 `direct`
2. 检查系统代理是否真的生效：控制台「路由规则」页会显示当前 `AutoConfigURL`
3. 手动访问 `http://127.0.0.1:6001/pac` 确认 PAC 服务正常返回内容
4. 若用 Firefox，确认它单独配置了 PAC URL（Firefox 默认不跟随系统代理）

**Q: 网站明明能访问，但访问日志里就是没有它？**

先分清两种情况，否则容易查错方向：

1. **该域名走了 PAC 的 `DIRECT`** → 流量根本没进 xray，日志里当然没有。
   PAC 是白名单：先在控制台「PAC 规则」里确认它不在代理域名清单中。
2. **日志本身没在写**。判断方法是：换一个**确定需要走代理**的域名
   （如 `google.com`）访问一次，再看日志有没有新增。
   如果连它也没有 → 不是域名的问题，是写入通道坏了。

> 自查手段：`Get-Item "$env:AppData\xpilot\logs\xpilot-access.log" | Select LastWriteTime`
> 看最后写入时间。光看「有没有那一条记录」分不清上面两种情况。

**Q: 某些国内网站变慢了？**
说明它被 PAC 交给了 xray，又被 xray 路由判给了 proxy。
PAC 是白名单：去控制台「PAC 规则」搜索该域名并确认是否需要保留在清单中，
改动后点「刷新 PAC」生效。

**Q: 想让某个国外网站直连？**
同上，确保它不在「PAC 规则」的代理域名清单里（白名单之外的域名一律直连）。
PAC 的优先级高于 xray 路由——PAC 判 DIRECT 的流量根本不会进入 xray。

**Q: 控制台页面顶部出现红色「与 xpilot 后端失去连接」横幅？**
说明 xpilot 进程已经不在了或内部接口无响应（桌面窗口的 `fetch` 请求失败）。按提示确认：

1. 任务管理器（或 `tasklist | findstr xpilot`）看 `xpilot.exe` 是否还在；
2. `netstat -ano | findstr :6001` 看 PAC 端口是否在监听——**没有 LISTENING 就说明进程已退出**；
3. 重新双击 `xpilot.exe`，页面不需要刷新，点横幅右侧的「重试」即可恢复。

此时页面上的数据是停住的旧值（按钮灰着、指标显示 `—`、历史只有「待执行（即将开始）」）
都是正常的降级表现，不是功能坏了。进程起来后所有数据会自动回来。

**Q: 弹「操作失败：TypeError: Failed to fetch」是什么意思？**
同上，就是连不上后端。但如果弹的是「操作失败：选点正在进行中」这类后端返回的文案，
说明后端活着、只是拒绝了这次操作（防重复触发），页面数据依然有效。
