//go:build windows

package app

// Windows 平台实现：系统代理 PAC 写注册表、端口占用靠 netstat/taskkill 清理、
// 子进程一律隐藏控制台窗口、网页上的"打开注册表"按钮真的能拉起 regedit。
//
// 这些能力在 Linux 上没有一一对应的东西（见 platform_linux.go），
// 所以按构建标签拆成两个文件：上层的 Service / EnsurePAC 逻辑完全共用，
// 只有这几处系统相关的动作分平台实现，两个平台都能编译、都能跑。

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

// RegProxyKey 是 Windows Internet Settings 的注册表路径，系统代理 PAC 写在这里。
const RegProxyKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// hideWin 给子进程加隐藏窗口标志。xpilot 是无控制台的后台程序，
// 不加的话每次调用 reg/netstat/taskkill 都会弹出一个黑色控制台窗口。
func hideWin(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return c
}

// killPortListeners 结束占用指定端口监听的进程（用于重启旧的 xray 实例）。
// Windows 上用 netstat -ano 拿到监听进程的 PID，再 taskkill 强杀。
func killPortListeners(port int) {
	out, err := hideWin(exec.Command("netstat", "-ano")).Output()
	if err != nil {
		return
	}
	killed := make(map[string]bool)
	for _, ln := range strings.Split(string(out), "\n") {
		if !strings.Contains(ln, "LISTENING") {
			continue
		}
		if !strings.Contains(ln, fmt.Sprintf(":%d ", port)) && !strings.Contains(ln, fmt.Sprintf(":%d]", port)) {
			continue
		}
		fields := strings.Fields(ln)
		if len(fields) == 0 {
			continue
		}
		pid := fields[len(fields)-1]
		if pid == "0" || killed[pid] {
			continue
		}
		killed[pid] = true
		hideWin(exec.Command("taskkill", "/F", "/PID", pid)).Run()
	}
}

// disableAutoDetect 关闭 WinINET 的自动探测（AutoDetect=0）。
// 不关的话系统可能优先走 WPAD，把我们写的 PAC 顶掉。
func disableAutoDetect() {
	hideWin(exec.Command("reg", "add", RegProxyKey, "/v", "AutoDetect", "/t", "REG_DWORD", "/d", "0", "/f")).Run()
}

// readPacURL 读当前注册表里的 AutoConfigURL。
func readPacURL() string {
	out, err := hideWin(exec.Command("reg", "query", RegProxyKey, "/v", "AutoConfigURL")).Output()
	if err != nil {
		return ""
	}
	f := strings.Fields(string(out))
	if len(f) >= 3 {
		return f[len(f)-1]
	}
	return ""
}

// refreshWininet 通知 WinINET 代理设置已变化，让浏览器等客户端立即重新读取。
func refreshWininet() {
	wininet := syscall.NewLazyDLL("wininet.dll")
	setOpt := wininet.NewProc("InternetSetOptionW")
	setOpt.Call(0, 39, 0, 0) // INTERNET_OPTION_SETTINGS_CHANGED
	setOpt.Call(0, 37, 0, 0) // INTERNET_OPTION_REFRESH
}

// setRegistryPAC 把 AutoConfigURL 指向指定 PAC 并广播刷新。
// 每次写入都附加新的随机参数：URL 变化强制浏览器重新拉取 PAC，
// 这样手动修改过的 PAC 规则（加分流等）最迟在下一轮运行就会生效。
// token 非空时把访问令牌也带上：浏览器取 PAC 脚本不带 Cookie，
// 没有令牌就取不到 PAC，系统代理会直接失效。
func setRegistryPAC(pacURL string, token string) string {
	// 剥掉可能残留的旧参数，避免出现连续两个问号
	if i := strings.IndexByte(pacURL, '?'); i >= 0 {
		pacURL = pacURL[:i]
	}
	full := pacURL + "?" + pacQuery(token)
	hideWin(exec.Command("reg", "add", RegProxyKey, "/v", "AutoDetect", "/t", "REG_DWORD", "/d", "0", "/f")).Run()
	hideWin(exec.Command("reg", "add", RegProxyKey, "/v", "AutoConfigURL", "/t", "REG_SZ", "/d", full, "/f")).Run()
	refreshWininet()
	fmt.Printf("系统代理 PAC 已切换: %s\n", full)
	return full
}

// clearRegistryPAC 删除系统 PAC 配置（AutoConfigURL）并广播刷新，用于"关闭代理"。
// 只删 PAC 项，不动 ProxyEnable/ProxyServer 等静态代理设置——那些不是 xpilot 写的。
func clearRegistryPAC() {
	hideWin(exec.Command("reg", "delete", RegProxyKey, "/v", "AutoConfigURL", "/f")).Run()
	hideWin(exec.Command("reg", "add", RegProxyKey, "/v", "AutoDetect", "/t", "REG_DWORD", "/d", "0", "/f")).Run()
	refreshWininet()
	fmt.Println("系统代理 PAC 已清除")
}

// openRegedit 写入注册表编辑器的 LastKey 并启动 regedit，
// 打开后直接定位到系统代理 PAC 所在的注册表位置。
// 注意：LastKey 只在 regedit 启动时读取，regedit 已开着时需先关闭它再点。
func (s *Service) openRegedit() error {
	const appletsKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Applets\Regedit`
	const lastKey = `计算机\HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	hideWin(exec.Command("reg", "add", appletsKey, "/v", "LastKey", "/t", "REG_SZ", "/d", lastKey, "/f")).Run()
	return exec.Command("regedit").Start()
}
