//go:build linux

package app

// Linux 平台实现：与 platform_windows.go 一一对应的另一套系统相关动作。
//
// 对应关系：
//
//	Windows（注册表）      →  Linux（GNOME gsettings）
//	AutoConfigURL         →  org.gnome.system.proxy autoconfig url
//	AutoDetect=0          →  mode=auto（PAC 模式）
//	netstat -ano/taskkill →  /proc/net/tcp + /proc/<pid>/fd（纯 Go，不依赖外部命令）
//	regedit               →  无对应物，网页按钮返回明确错误
//
// 重要差异：Linux 的"系统代理"是桌面环境（GNOME）的概念，不是内核概念。
// 在纯服务器 / 容器 / SSH 会话里没有 gsettings schema，也没有 PAC 可设置，
// 此时系统代理那几件事退化为"打印提示 + 返回 PAC 地址"，
// 用户改用环境变量 http_proxy / https_proxy 指向 127.0.0.1:10808 即可，
// xpilot 自身的代理实例与 Web 控制台完全不受影响。

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// gnomeProxySchema 是 GNOME 的系统代理 schema，PAC 相关键都在它下面。
const gnomeProxySchema = "org.gnome.system.proxy"

// gsettingsTimeout 是单条 gsettings 命令的超时。
// 无头环境里 dconf 有可能卡在总线连接上，不能让它拖住整个启动流程。
const gsettingsTimeout = 5 * time.Second

// hideWin 在 Linux 上是空操作：子进程没有"控制台窗口"这个概念，
// 而且 xpilot 自己的 stdout 已经重定向到日志文件，子进程继承的就是日志句柄。
func hideWin(c *exec.Cmd) *exec.Cmd {
	return c
}

// killPortListeners 结束占用指定端口监听的进程（用于重启旧的 xray 实例）。
//
// Linux 上没有 netstat -ano/taskkill 那套，但 /proc 本身就够用：
//  1. 从 /proc/net/tcp、/proc/net/tcp6 里找出本地端口等于目标端口、
//     状态为 LISTEN（st=0A）的连接，取走它的 inode；
//  2. 扫 /proc/<pid>/fd/*，把软链接指向 socket:[inode] 的进程认出来；
//  3. SIGKILL 掉这些 PID。
//
// 纯 Go 实现，不依赖 fuser/lsof/net-tools —— 这些在精简发行版里常常没装。
func killPortListeners(port int) {
	inodes := listenSocketInodes(port)
	if len(inodes) == 0 {
		return
	}
	for _, pid := range socketOwners(inodes) {
		if pid == os.Getpid() {
			continue // 绝不杀自己：端口可能被本进程内的 xray 实例占着
		}
		proc, err := os.FindProcess(pid)
		if err != nil {
			continue
		}
		if err := proc.Kill(); err == nil {
			fmt.Printf("已结束占用端口 %d 的进程: PID %d\n", port, pid)
		}
	}
}

// listenSocketInodes 返回在指定端口上处于 LISTEN 状态的 socket inode 集合。
func listenSocketInodes(port int) map[string]bool {
	inodes := make(map[string]bool)
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		data, err := os.ReadFile(f)
		if err != nil {
			continue // 内核没开 ipv6、或 /proc 不可读
		}
		lines := strings.Split(string(data), "\n")
		for i, ln := range lines {
			if i == 0 {
				continue // 表头
			}
			fields := strings.Fields(ln)
			if len(fields) < 10 {
				continue
			}
			if fields[3] != "0A" {
				continue // 0A = TCP_LISTEN
			}
			sep := strings.LastIndex(fields[1], ":")
			if sep < 0 {
				continue
			}
			p, err := strconv.ParseInt(fields[1][sep+1:], 16, 32)
			if err != nil || int(p) != port {
				continue
			}
			inodes[fields[9]] = true // inode
		}
	}
	return inodes
}

// socketOwners 返回持有这些 socket 的进程 PID（去重后）。
func socketOwners(inodes map[string]bool) []int {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	seen := make(map[int]bool)
	var pids []int
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue // /proc 下有非数字目录
		}
		fdDir := filepath.Join("/proc", e.Name(), "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue // 别的用户的进程读不到 fd 目录，或进程已经退出
		}
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil {
				continue
			}
			// 形如 socket:[12345]
			if !strings.HasPrefix(link, "socket:[") || !strings.HasSuffix(link, "]") {
				continue
			}
			if inodes[link[len("socket:["):len(link)-1]] {
				if !seen[pid] {
					seen[pid] = true
					pids = append(pids, pid)
				}
				break
			}
		}
	}
	return pids
}

// disableAutoDetect 在 Linux 上是空操作：GNOME 没有 Windows 那个
// AutoDetect（WPAD 自动探测）开关，PAC 模式由 mode=auto 单独表达。
func disableAutoDetect() {}

// gsettingsAvailable 判断当前环境能否改 GNOME 系统代理。
// 需要三件事同时成立：装了 gsettings、有会话总线（dconf 靠它落盘）、
// 而且装了 org.gnome.system.proxy 这套 schema（纯服务器 / KDE / XFCE 都没有）。
//
// 少任何一条都退化成"只给提示不改设置"，而不是让上层反复看到看不懂的
// "exit status 1"。结果缓存起来：这套判断在启动与运行期会被反复问到。
var (
	gsettingsOnce sync.Once
	gsettingsOK   bool
)

func gsettingsAvailable() bool {
	gsettingsOnce.Do(func() {
		if _, err := exec.LookPath("gsettings"); err != nil {
			return
		}
		if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
			return
		}
		out, err := runGsettings("list-schemas")
		if err != nil {
			return
		}
		gsettingsOK = strings.Contains(string(out), gnomeProxySchema)
	})
	return gsettingsOK
}

// runGsettings 执行一条 gsettings 命令，带超时保护。
func runGsettings(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gsettingsTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "gsettings", args...).Output()
	if ctx.Err() != nil {
		return "", errors.New("gsettings 执行超时")
	}
	return string(out), err
}

// readPacURL 读当前 GNOME 系统代理里的 PAC 地址（autoconfig url）。
// 没有 gsettings 或读不到时返回空串，表示"当前没有启用 PAC"。
func readPacURL() string {
	if !gsettingsAvailable() {
		return ""
	}
	out, err := runGsettings("get", gnomeProxySchema, "autoconfig", "url")
	if err != nil {
		return ""
	}
	// gsettings 的输出带单引号：'http://127.0.0.1:6001/pac?abc'
	return strings.Trim(strings.TrimSpace(out), "'")
}

// setRegistryPAC 把系统代理指向指定 PAC 并刷新。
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

	if !gsettingsAvailable() {
		fmt.Println("当前环境无法改 GNOME 系统代理（缺 gsettings / 会话总线 / org.gnome.system.proxy schema），未写入系统代理。")
		fmt.Printf("请改用环境变量接入代理: export http_proxy=http://127.0.0.1:%d https_proxy=http://127.0.0.1:%d\n",
			FixedMainPort, FixedMainPort)
		return full
	}

	// mode=auto 表示走 PAC（autoconfig），与 Windows 的 AutoConfigURL 等价
	if _, err := runGsettings("set", gnomeProxySchema, "mode", "auto"); err != nil {
		fmt.Printf("写入 GNOME 系统代理模式失败: %v\n", err)
		return full
	}
	if _, err := runGsettings("set", gnomeProxySchema, "autoconfig", "url", full); err != nil {
		fmt.Printf("写入 GNOME 系统代理 PAC 地址失败: %v\n", err)
		return full
	}
	fmt.Printf("系统代理 PAC 已切换: %s\n", full)
	return full
}

// clearRegistryPAC 清除系统 PAC 配置，用于"关闭代理"。
// 只清 PAC 与代理模式，不动用户自己设的静态代理项。
func clearRegistryPAC() {
	if !gsettingsAvailable() {
		fmt.Println("当前环境无法改 GNOME 系统代理，系统代理未改动。")
		return
	}
	if _, err := runGsettings("reset", gnomeProxySchema, "autoconfig", "url"); err != nil {
		fmt.Printf("重置 GNOME 系统代理 PAC 地址失败: %v\n", err)
	}
	if _, err := runGsettings("set", gnomeProxySchema, "mode", "none"); err != nil {
		fmt.Printf("关闭 GNOME 系统代理失败: %v\n", err)
	}
	fmt.Println("系统代理 PAC 已清除")
}

// openRegedit 在 Linux 上没有对应物：系统代理由 gsettings 或环境变量控制，
// 没有注册表可以打开。返回明确错误，让网页按钮给出可理解的提示。
func (s *Service) openRegedit() error {
	return errors.New("Linux 没有注册表；系统代理请用 gsettings 设置，或改用 http_proxy/https_proxy 环境变量")
}
