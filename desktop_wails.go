package main

// 桌面版入口：Wails v3。
//
// 架构要点（参考 D:\code\wails_v3\wcj-go-qrcode）：
//   - application.New 创建应用；Assets 直接挂 app.Service 的 WebHandler，
//     页面、/api 与运行报告全部由桌面窗口同源提供（6001 端口只提供 PAC）；
//   - RegisterService 绑定 DesktopService，供前端/调试调用原生能力；
//   - 单实例：第二次启动默认唤醒已有窗口；带 -s 时保持已有窗口状态不变；
//   - -s 静默启动：首实例窗口初始隐藏，只留托盘图标（application.New 内完成单实例检测）；
//   - 关闭窗口只隐藏不退出（代理是常驻服务），托盘菜单负责显示/退出；
//   - 退出时 OnShutdown 统一清理系统 PAC 与内嵌 xray。

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"runtime"
	"sync"

	"xpilot/app"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// startMinimizedFlag 是静默启动参数：带 -s 启动时主窗口初始隐藏，只留托盘图标。
const startMinimizedFlag = "-s"

// wantsStartMinimized 判断命令行参数里是否带了 -s。
// 首实例用它决定窗口是否初始隐藏；单实例回调用它解析第二个实例的启动参数，
// 判断这次启动是否应当打扰已运行实例的窗口状态。
func wantsStartMinimized(args []string) bool {
	for _, arg := range args {
		if arg == startMinimizedFlag {
			return true
		}
	}
	return false
}

// DesktopInfo 是桌面端信息快照，通过 Wails 绑定暴露给前端/调试工具。
type DesktopInfo struct {
	App       string `json:"app"`
	Version   string `json:"version"`
	BuildTime string `json:"buildTime"`
	GoVersion string `json:"goVersion"`
	Platform  string `json:"platform"`
	DataDir   string `json:"dataDir"`
	Mode      string `json:"mode"`
}

// DesktopService 是注册到 Wails 的服务对象。
// 所有以 (*DesktopService) 为接收者的导出方法都会成为前端可调用的绑定。
type DesktopService struct {
	app     *application.App
	svc     *app.Service
	window  *application.WebviewWindow
	dataDir string
	quit    sync.Once
}

// Info 返回桌面端运行信息。
func (d *DesktopService) Info() DesktopInfo {
	return DesktopInfo{
		App:       "xpilot",
		Version:   Version,
		BuildTime: BuildTime,
		GoVersion: runtime.Version(),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
		DataDir:   d.dataDir,
		Mode:      "desktop",
	}
}

// OpenDataDir 在文件管理器中打开用户数据目录（%AppData%\xpilot）。
func (d *DesktopService) OpenDataDir() error {
	return openPath(d.dataDir)
}

// OpenLogsDir 在文件管理器中打开日志目录。
func (d *DesktopService) OpenLogsDir() error {
	return openPath(d.svc.LogDir)
}

// ShowWindow 显示并聚焦桌面窗口。
func (d *DesktopService) ShowWindow() {
	if d.window == nil {
		return
	}
	d.window.Show()
	d.window.Focus()
}

// HideWindow 隐藏桌面窗口，代理与 HTTP 控制台继续运行。
func (d *DesktopService) HideWindow() {
	if d.window != nil {
		d.window.Hide()
	}
}

// Quit 关闭代理并退出程序（托盘“退出”走这里）。
func (d *DesktopService) Quit() {
	d.quit.Do(func() {
		d.svc.Shutdown()
		if d.app != nil {
			d.app.Quit()
		}
	})
}

// openPath 用系统文件管理器打开目录。
func openPath(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}

// runApp 拉起 Wails v3 应用。必须在 main goroutine 调用。
func runApp(svc *app.Service, baseDir string) {
	// -s：静默启动，代理照常拉起，但主窗口一开始就藏进系统托盘。
	startMinimized := wantsStartMinimized(os.Args[1:])
	if startMinimized {
		fmt.Println("-s 静默启动：主窗口初始隐藏，仅驻留系统托盘")
	}

	// 共用 WebView2 用户数据目录：与自研其它 Wails 程序共享浏览器进程与登录态。
	udfPath, udfErr := EnsureSharedUserDataDir()
	if udfErr != nil {
		log.Printf("[WARN] %v", udfErr)
	}

	icon := iconBytes()

	var mainWindow *application.WebviewWindow

	wailsApp := application.New(application.Options{
		Name:        "xpilot 代理管家",
		Description: "常驻代理管家：节点选点、系统 PAC 与 Web 控制台",
		Icon:        icon,
		Assets: application.AssetOptions{
			// 控制台页面、/api 与运行报告全部由 app.Service.WebHandler 提供；
			// 6001 端口只提供 PAC 文件，不再暴露控制台页面。
			Handler:        svc.WebHandler(),
			DisableLogging: true,
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: udfPath,
			// 关掉最后一个窗口不退出：xpilot 是常驻代理，窗口只是控制台。
			DisableQuitOnLastWindowClosed: true,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "xpilot-3f7a5d2e-8c41-4b96-a0d3-6e1f9b2c7a54",
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				// 第二次以 -s 启动：只确保有实例在跑，绝不改变已有窗口的显示/隐藏状态。
				// 不带 -s 时保持原行为——唤醒已有窗口（托盘左键/菜单同理）。
				if wantsStartMinimized(data.Args) {
					fmt.Println("已有实例在运行，-s 静默启动：保持当前窗口状态不变")
					return
				}
				if mainWindow != nil {
					mainWindow.UnMinimise()
					mainWindow.Show()
					mainWindow.Focus()
				}
			},
		},
		OnShutdown: func() {
			svc.Shutdown()
		},
	})

	// 服务端状态变化通过 Wails 原生事件推送给前端（Vue 用 @wailsio/runtime 监听），
	// 取代之前不可用的 SSE 与定时轮询。
	app.SetEventSink(func(name string, data interface{}) {
		wailsApp.Event.Emit(name, data)
	})

	// 单实例检测在 application.New 内完成：第二实例到这里已退出，
	// 以下启动动作只会由唯一实例执行。
	svc.EnsurePAC()
	if !app.PortListening(app.FixedMainPort) {
		if err := svc.StartMainFromConfig(); err == nil {
			fmt.Println("已用现有配置恢复主实例")
		}
	}

	go svc.Listen()
	go svc.Loops()

	desktop := &DesktopService{
		app:     wailsApp,
		svc:     svc,
		dataDir: baseDir,
	}
	wailsApp.RegisterService(application.NewService(desktop))

	mainWindow = wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "xpilot 代理管家",
		Width:            1180,
		Height:           860,
		MinWidth:         960,
		MinHeight:        640,
		URL:              "/",
		BackgroundColour: application.NewRGB(22, 24, 31),
		// Hidden 让 WebView 照常初始化，但窗口不闪一下就直接进托盘；
		// 托盘单击/「显示控制台」调用 Show() 即可唤出。
		Hidden: startMinimized,
	})
	desktop.window = mainWindow

	// 点窗口关闭按钮：隐藏到托盘，代理继续跑。
	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		mainWindow.Hide()
	})

	setupTray(wailsApp, desktop, icon)

	if err := wailsApp.Run(); err != nil {
		log.Printf("Wails 运行失败: %v", err)
	}
}

// setupTray 创建系统托盘：左键单击唤出控制台，右键菜单提供显示控制台 /
// 环境变量配置 / 数据与日志目录 / 退出。图标点击必须显式绑定 OnClick，否则在
// Windows 上 Wails 只装一个空处理器，点击图标不会弹出窗口。
func setupTray(wailsApp *application.App, desktop *DesktopService, icon []byte) {
	tray := wailsApp.SystemTray.New()
	if len(icon) > 0 {
		tray.SetIcon(icon)
	}
	tray.SetTooltip("xpilot 代理管家")

	// 左键单击托盘图标：唤出并聚焦主窗口。
	// 关键：必须显式设置 OnClick。否则 Wails 在 Windows 上只装一个空处理器
	// （仅打印 "Left Button Clicked" 调试日志），表现为「点了图标没弹窗」。
	tray.OnClick(func() {
		desktop.ShowWindow()
	})
	// 双击同样唤出（部分系统上双击不会先派发单击）。
	tray.OnDoubleClick(func() {
		desktop.ShowWindow()
	})

	menu := application.NewMenu()
	menu.Add("显示控制台").OnClick(func(*application.Context) {
		desktop.ShowWindow()
	})
	menu.Add("环境变量").OnClick(func(*application.Context) {
		desktop.ShowWindow()
		// 唤出控制台并直接切到「环境变量」配置页：Vue 按 ?tab=env 初始化菜单。
		// 放 goroutine 里，避免托盘回调若运行在主线程时 ExecJS 内部 InvokeSync 自锁。
		if desktop.window != nil {
			go desktop.window.ExecJS("window.location.search = '?tab=env'")
		}
	})
	menu.AddSeparator()
	menu.Add("打开数据目录").OnClick(func(*application.Context) {
		if err := desktop.OpenDataDir(); err != nil {
			log.Printf("打开数据目录失败: %v", err)
		}
	})
	menu.Add("打开日志目录").OnClick(func(*application.Context) {
		if err := desktop.OpenLogsDir(); err != nil {
			log.Printf("打开日志目录失败: %v", err)
		}
	})
	menu.AddSeparator()
	menu.Add("退出 xpilot").OnClick(func(*application.Context) {
		desktop.Quit()
	})

	tray.SetMenu(menu)
}

// iconBytes 返回托盘/关于框用的图标（内嵌的 512 PNG）。
// 读取失败时返回 nil，托盘会用默认图标，不影响主流程。
func iconBytes() []byte {
	data, err := embeddedFS.ReadFile("html/icon-512.png")
	if err != nil {
		log.Printf("读取内嵌图标失败: %v", err)
		return nil
	}
	return data
}
