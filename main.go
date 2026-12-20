// xpilot 常驻代理管家入口（Wails v3 桌面版）。
//
// 业务实现见 app 包；本文件只负责通用 bootstrap：
//   - 内嵌资源与旧文件迁移（app.ReleaseEmbedded / app.MigrateLegacyFiles）
//   - 用户数据目录、html/config/logs 目录创建
//   - 接管 stdout 到 logs/xpilot.log（windowsgui 模式无控制台）
//   - Web 控制台 + PAC + 调度循环（app.Service）
//   - 进入桌面版（Wails v3 窗口）：desktop_wails.go
//
// 内嵌资源（//go:embed 不支持 .. 路径）必须留在 main 包：html/ 目录与本文件同级，
// 把 embed.FS 通过 app.EmbeddedAssets 暴露给 app 包使用。
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"xpilot/app"
)

// Version 是应用版本号（与 build/config.yml 的 info.version 保持一致）。
var Version = "1.0.0"

// BuildTime 由构建时通过 -ldflags 注入，例如：
//
//	-X main.BuildTime=2026-12-19T14:00:00
var BuildTime = "dev"

//go:embed html/pac html/geoip.dat html/geosite.dat
// html/icon-512.png 仅在内存中供桌面托盘使用，不再释放到用户数据目录。
//go:embed html/icon-512.png
var embeddedFS embed.FS

// 前端是 Vite 构建出的 frontend/dist，整个目录编译进 exe；运行期不再把页面释放到磁盘。
//go:embed all:frontend/dist
var frontendDist embed.FS

func main() {
	app.RunReport.Started = time.Now()
	exePath, err := os.Executable()
	if err != nil {
		fmt.Printf("无法获取程序路径: %v\n", err)
		os.Exit(1)
	}
	exeDir := filepath.Dir(exePath)

	baseDir, err := app.AppDataDir()
	if err != nil {
		fmt.Printf("无法确定用户数据目录: %v\n", err)
		os.Exit(1)
	}
	for _, d := range []string{
		baseDir,
		filepath.Join(baseDir, "html"),
		filepath.Join(baseDir, "config"),
		filepath.Join(baseDir, "logs"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			fmt.Printf("创建目录 %s 失败: %v\n", d, err)
			os.Exit(1)
		}
	}

	if f, err := os.OpenFile(filepath.Join(baseDir, "logs", "xpilot.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		os.Stdout = f
		os.Stderr = f
		defer f.Close()
	}
	fmt.Printf("运行数据目录: %s\n", baseDir)
	fmt.Printf("xpilot 启动，构建时间: %s\n", BuildTime)

	app.MigrateLegacyFiles(exeDir, baseDir)
	app.ReleaseEmbedded(baseDir, embeddedFS)

	// 默认 PAC 只作为首次运行的域名种子注入数据库，不再释放到磁盘：
	// 运行期 PAC 由 xpilot.db 的域名清单动态生成（见 app.Service.pacHandler）。
	if pacData, err := embeddedFS.ReadFile("html/pac"); err == nil {
		app.SetEmbeddedPAC(pacData)
	} else {
		fmt.Printf("警告: 读取内嵌默认 PAC 失败: %v\n", err)
	}

	for _, name := range []string{"geoip.dat", "geosite.dat"} {
		if _, err := os.Stat(filepath.Join(baseDir, "html", name)); err != nil {
			fmt.Printf("警告: 用户数据目录 html 下缺少 %s，xray 分流将无法启动；请把该文件放入 %s\\html\n", name, baseDir)
		}
	}

	svc := app.NewService(baseDir)
	if sub, err := fs.Sub(frontendDist, "frontend/dist"); err == nil {
		svc.SetWebAssets(sub)
	} else {
		fmt.Printf("警告: 前端资源加载失败: %v\n", err)
	}

	app.SetupXrayAssetLocation(filepath.Join(baseDir, "html"))

	if err := app.SetupXrayLogging(svc.LogDir); err != nil {
		fmt.Printf("警告: 接管 xray 日志失败，访问日志将不可用: %v\n", err)
	}

	// 桌面版在此处完成 Wails 单实例检测（第二个实例会直接退出并唤醒已有窗口），
	// 因此 EnsurePAC / 主实例恢复 / HTTP 监听统一下沉到 runApp，避免第二实例
	// 在退出前误改注册表 PAC 或抢占 10808 端口。
	runApp(svc, baseDir)
}
