# xpilot 改造为 Wails v3 桌面项目

## 任务要求

### 用户原始 QUERY

> 参考D:\code\wails_v3\wcj-go-qrcode这个项目架构，将当前项目改造成wails v3项目

### 明确调整

- 2026-12-19：用户要求去掉服务版入口，只保留 Wails v3 桌面版；删除 `desktop_server.go` 与 `build:server` / `run:server` 任务，不再提供 `-tags server` 构建。
- 2026-12-19：控制台界面改为左侧边栏菜单，每个菜单对应一个独立页面（原顶部 tab 页保持不变的数据与行为）。
- 2026-12-19：控制台由单文件 `html/console.html` 改造成 Vue 3 + Vite 单页应用（`frontend/`），构建产物 `frontend/dist` 内嵌进 exe；删除旧 `html/console.html`。
- 2026-12-19：按用户要求调整端口与控制台边界：`6001` 只提供 `/pac`，不再暴露控制台页面、PWA 资源与 `/api`；控制台只在桌面窗口内使用。因 Windows Wails 资产服务无法承载 SSE，先改为轮询，随后按用户要求改成 Wails 原生事件（`xpilot:event` / `xpilot:access-log` / `xpilot:report`，前端 `@wailsio/runtime` Events.On）。移除「关闭代理」按钮与 `/api/shutdown`，退出程序统一由托盘「退出 xpilot」触发清理。
- 2026-12-19：报告功能改为侧边栏「选点报告」菜单页面；不再生成 `xpilot-report.html`，每次选点把报告数据写入用户数据目录下的 `reports.db`（SQLite，纯 Go 驱动 modernc.org/sqlite），菜单页面通过 `/api/reports`、`/api/report` 读取并渲染。
- 2026-12-20：运行数据库统一改名为 `xpilot.db`（旧 `reports.db` 启动时自动改名，含 WAL/SHM）；系统托盘图标左键/双击显式绑定「唤出并聚焦主窗口」，修复点击不弹窗。
- 2026-12-20：PAC 改为动态生成——域名清单存入 `xpilot.db` 的 `pac_domains` 表，`html/pac` 不再落盘（仅作首次启动的默认种子，旧文件域名一次性迁入数据库），`/pac` 与 `/api/file?name=pac` 均由数据库生成。

### 需求清单

- [x] r1 (must, delivery)：当前项目 xpilot 改造为 Wails v3 项目，入口、服务绑定、窗口、构建体系参考 `D:\code\wails_v3\wcj-go-qrcode`。
- [x] r2 (must, content_quality)：保留现有 Web 控制台、PAC 服务、内嵌 xray 选点/自愈等全部业务能力，不因改造退化。
- [x] r3 (must, content_quality)：去掉 server 入口，仅保留 Wails v3 桌面版；浏览器/PWA 访问 6001 控制台的能力保留。
- [x] r4 (must, delivery)：改造后桌面版可实际编译通过，既有测试通过。
- [x] r5 (ideal, content_quality)：桌面端提供后台常驻体验（关闭窗口不退出、托盘入口、单实例），并更新 README/构建脚本说明。
- [x] r6 (must, content_quality)：控制台已改为左侧边栏菜单导航，原每个 tab 页对应一个菜单页面；保留页面数据、SSE、文件加载和 `?tab=` 直达行为。
- [x] r7 (must, delivery)：控制台改造成 Vue 3 + Vite，保留原控制台全部页面与行为（状态/参数/路由/日志/PAC/xray/xpilot、SSE、搜索、文件查看、PWA），前端构建接入 Wails/打包流程与文档。
- [x] r8 (must, delivery)：`6001` 仅返回 PAC 文件；控制台与 `/api` 仅由桌面窗口内部提供；访问日志与选点状态通过 Wails 原生事件刷新；退出程序时清理 PAC 并停 xray。
- [x] r9 (must, delivery)：报告改为「选点报告」菜单页面；报告 HTML 生成替换为 SQLite 持久化（`reports.db`），页面展示列表与详情。

## 环境理解

- 当前项目：Go 1.27.1，模块 `xpilot`；`main.go` 负责数据目录/日志/内嵌资源释放，`app` 包为业务（HTTP 控制台 6001 + PAC + xray-core 选点 + 看门狗）；改造前前端为 `html/console.html` 单文件 + PWA 资源，现为 `frontend/`（Vue 3 + Vite）构建出的 `frontend/dist`，由 `app` 包的 HTTP mux 提供。
- 参考项目：Wails v3.1.0；`main.go` 用 `application.New` + `Assets` + `Window.NewWithOptions`；服务通过 `RegisterService` 绑定；`golang` 包承载绑定方法；`build/` 下有 config.yml、各平台 Taskfile、Windows 图标/manifest/NSIS；根 `Taskfile.yml` 提供 build/dev/package；支持 `-tags server` 构建无 GUI 服务版。
- 本机已安装 wails3 v3.1.0，模块缓存已有 `github.com/wailsapp/wails/v3@v3.1.0`；Python/Node 可用；`task` 命令未确认存在。
- Wails v3 资产服务支持 `AssetOptions.Middleware`，可在同源下挂接现有 mux（含 SSE，支持 Flush）。窗口页面加载自 `wails.localhost` 资产服务，API 与页面同源。
- 现有控制台通过绝对路径 `/api/...`、`/pac`、`/html/...` 访问后端，无需改前端脚本即可在同源中间件下工作。
- 当前只保留 Windows 桌面版；server 入口与 `-tags server` 构建已按用户要求移除。

## 规划及进度

### 当前计划

- [x] 分析两个项目结构与 Wails v3 API
- [x] 拆分入口：通用 bootstrap + `desktop_wails.go` 桌面入口（server 入口已按用户要求于后续删除）
- [x] app 包新增 Wails 同源 handler、可复用 Shutdown、Wails 主机名 PAC 处理
- [x] 添加 Wails v3 依赖与桌面服务/窗口/托盘/单实例
- [x] 参照参考项目补齐 Taskfile.yml、build/config.yml、build/windows/*、图标
- [x] 更新构建脚本（Windows 桌面）与 README
- [x] 编译、测试与桌面构建验证
- [x] 控制台侧边栏菜单布局改造（已完成，桌面/移动端截图复验通过）
- [x] 按用户调整移除 server 入口（desktop_server.go、build:server 任务、Linux server 构建说明）
- [x] 控制台改造成 Vue（frontend/ + Vite 构建，frontend/dist 内嵌进 exe，旧 console.html 已删除）
- [x] 补齐 Vue 版与原控制台的行为差异（路由总览、刷新 PAC 反馈与 PAC 页重载、运行报告防缓存、窄屏菜单滚动、PWA 离线外壳缓存 Vite 资源）
- [x] 更新构建链与文档：wails3 task 先 npm build；build-local.ps1 回退路径也会构建前端；README/迁移文档同步
- [x] 6001 端口收窄为仅 `/pac`（`pacMux`），控制台/接口仅 Wails 桌面窗口可用；实时更新改为 Wails 原生事件（`app/events.go` + `@wailsio/runtime`）；移除「关闭代理」按钮与 `/api/shutdown`
- [x] 选点报告改为 SQLite：新增 `app/report_store.go`（表 `reports`）、`/api/reports` 与 `/api/report`、Vue `ReportPage.vue` 侧边栏菜单；移除 `writeHTML`/`xpilot-report.html` 生成与 `/html/` 路由
- [x] xray-core 升级：从 `v1.260327.0` 升级到上游最新发布 `v26.11.9`（提交 676eaf66，Go 模块伪版本 `v1.260327.1-0.20261109052709-676eaf66f8f0`）。上游 v26 标签的 go.mod 仍声明 `module github.com/xtls/xray-core`（不带 `/v26`），Go 模块系统不能直接按 v26 标签升级，因此用发布提交的伪版本锁定；`go test`/`go vet`/Wails 构建通过。
- [x] 运行状态页增加当前节点二维码：`applyWinner` 把当前 vless:// 分享链接持久化到 `config/current-node.txt`（旧数据从 `config.json` 反解），`/api/config` 下发 `currentLink`，Vue 用 `qrcode` 生成二维码供手机 v2rayNG 扫码导入。
- [x] 应用清单改为 `requireAdministrator`（与其它共用 WebView2 UDF 的 Wails v3 应用一致），重新生成 syso 后验证 exe 内已包含 `requireAdministrator`；参数页全部数字输入改为纯文本输入、表单改为三列。
- [x] 新增「限定国家」配置（`country`: `all` / `us` / `jp`，默认 `all`）：订阅节点完成协议过滤后筛选目标国家再进入去重/TCP/xray 实测。判断顺序：节点名称（国旗/国家名/城市名，已明确标注其它国家时不再回退）→ 解析域名并查询本地 `geoip.dat`（GeoIPList 协议，us/jp 区间二分查询，DNS 结果缓存）→ 无法判断则移除。报告记录本次国家筛选条件。新增 `TestMatchCountry`、`TestCountryConfigValidation`、`TestCountryMatcherIPFallback`。

### 未解决项与下一步

- 已确认：`wails3 task` 自带 task 运行器，无需安装 go-task；`wails3 task windows:build` 与根 `build` 均可执行。
- `scripts/build-linux.ps1`、`scripts/README-linux.txt` 等旧 server 文件仍在仓库中，但已停用且不再被 README 引用；未删除（避免未经确认删除用户原有文件）。
- 桌面窗口未做人工图形界面点击验证（启动会真实改写 HKCU PAC 并拉起 xray），改用 WebHandler 同源 httptest + 构建成功作为证据；用户可自行运行 `build/bin/xpilot.exe` 验收。

## 关键证据及证据分析

- 参考项目 main.go：`application.New` + `Assets: AssetFileServerFS(frontendDist)` + `RegisterService` + `Window.NewWithOptions` + `Run`。
- Wails v3 `AssetOptions.Middleware` 可拦截请求；`assetserver` 对 `http.Flusher` 有支持。
- Wails v3 `SystemTray.New()`、`Menu.Add().OnClick()`、`Window.RegisterHook(events.Common.WindowClosing, ...)`（可 `Cancel()`）。
- 现有 `app.Service.newMux()` 提供控制台/API/PAC/静态资源全部路由，`handleShutdown` 清理 PAC + 停 xray + `os.Exit`。
- 改造结果（2026-12-19）：
  - 桌面版构建：`wails3 task windows:build BUILD_TIME=...` 成功，产物 `build/bin/xpilot.exe`（65.7 MB，含 icon/manifest syso）。
  - server 版（已按用户要求移除）：此前的 Windows server 与 Linux ELF 构建仅作为历史记录，当前代码与构建任务不再提供。
  - `go test ./...` 全绿（`xpilot` + `xpilot/app`），`go vet ./...` 通过。
  - 新增 `app/webhandler_test.go` 覆盖同源控制台/PWA 路由与 wails.localhost PAC 判定。
  - 最终复验（2026-12-19）：`go build -tags production` 桌面版通过、`go test ./...` 全绿；新增 `Version = "1.0.0"` 并修正 NSIS `wails_tools.nsh` 中残留的参考项目名称（改为 xpilot）。
  - 按用户调整（2026-12-19）：已删除 `desktop_server.go` 与 `build:server`/`run:server` 任务，`desktop_wails.go` 去掉 `!server` 构建标签；`scripts/build-linux.ps1` 等旧 server 文件保留但标记停用（未删除）。
  - PowerShell 复验（2026-12-19 14:09）：`pwsh -File scripts/build-local.ps1 -NoDeploy` 成功产出 `build/bin/xpilot.exe`（65.7 MB），临时 `.syso` 已清理。
  - 侧边栏改造（2026-12-19）：顶部 7 个 tab 改为左侧边栏菜单，菜单与 7 个页面一一对应；页面标题/副标题随切换更新，窄屏菜单横向滚动，`?tab=` 直达保留。用本地桩服务 + Edge 无头截图验证 status/cfg/pac 桌面布局与 620px 移动端布局；顺带把待执行时间改用 fmtTime 显示，消除历史列表首行文字重叠。
  - 新界面已重新构建进 `build/bin/xpilot.exe`（2026-12-19 14:14，构建脚本退出码 0）。
  - Vue 改造（2026-12-19）：`frontend/`（Vue 3 + Vite）包含 App.vue、store.js、6 个页面组件（另以 FilePage 复用承载 xray/xpilot 配置）、ProbeFlow/Sparkline 组件；`main.go` 用 `//go:embed all:frontend/dist` 内嵌，`app.Service.SetWebAssets` 提供 SPA 静态资源与回落；PWA 的 manifest/sw.js/图标仍释放到 `%AppData%\xpilot\html`，sw.js 缓存 `xpilot-v2` 并预缓存 Vite 哈希资源。旧 `html/console.html` 已删除，`app/assets.go` 不再释放它。
  - 端口/日志修复（2026-12-19）：访问日志空白根因是 Wails v3 Windows 资产响应写入器不支持 `http.Flusher`（响应整体缓冲到 Finish），SSE 在桌面窗口无法送达。最终按用户要求改为 Wails 原生事件：Go 侧 `app.SetEventSink` 注入 `wailsApp.Event.Emit`，`xpilot:event` 推送选点阶段/完成，`xpilot:access-log` 合并通知后日志页拉取 `GET /api/access-log` 快照，`xpilot:report` 通知报告页刷新；前端依赖 `@wailsio/runtime`。`6001` 改用 `pacMux` 只注册 `/pac`（页面/接口/PWA 资源均 404，令牌错误直接 403）；删除关闭代理按钮与 `/api/shutdown`，退出由托盘 Quit 清理 PAC 与 xray。新增 `TestPACOnlyRoutes`、`TestAccessLogSnapshot`、`TestPushEventUsesWailsEventSink`。

## 工具使用与问题反馈

- 本机无独立 `task` 命令；`wails3 task` 可直接运行 Taskfile.yml 与 build/*/Taskfile.yml。
- PowerShell 下运行 `scripts/build-local.ps1` 时，Taskfile 里用 `rm -f wails_windows_*.syso` 清理临时资源，在 cmd/PowerShell 环境报 `"rm": executable file not found in $PATH`（exit 127），导致构建失败。已改为 Windows 使用 `cmd /c "if exist ... del /q ..."`，Linux/macOS 使用 `rm -f`；用 `pwsh -File scripts/build-local.ps1 -NoDeploy` 实测构建通过，且无 `.syso` 残留。
- `wails3 generate icons` 在 Windows 上因缺少 build/darwin 目录报 icns 错误，但 icon.ico 已生成；Windows 构建不受影响。

## 中间产物与文档

- 本文件。
- 新增/修改交付文件：`main.go`、`desktop_wails.go`、`webview_udf.go`、`Taskfile.yml`、`build/config.yml`、`build/Taskfile.yml`、`build/windows/*`、`app/webhandler_test.go`、`app/service.go`、`scripts/build-local.ps1`、`README.md`、`go.mod`/`go.sum`、`.gitignore`。
- Vue 改造交付文件：`frontend/index.html`、`frontend/package.json`、`frontend/package-lock.json`、`frontend/vite.config.js`、`frontend/src/main.js`、`App.vue`、`store.js`、`format.js`、`style.css`、`components/ProbeFlow.vue`、`components/Sparkline.vue`、`pages/{Status,Config,Route,Log,Pac,File}Page.vue`、`embed_test.go`、`html/sw.js`、`html/console.html`（已删除）、`tools/{shot,verify_console,bench_pac_frame}.js`、`WAILS_V3_MIGRATION.md`。
- UI 复验截图（临时）：`C:\Users\WANGCH~1\AppData\Local\Temp\xpilot-ui\status2.png`、`cfg.png`、`pac.png`、`mobile.png`。
- 已删除：`desktop_server.go`（按用户要求移除 server 入口）。
