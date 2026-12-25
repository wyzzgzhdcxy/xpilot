//go:build windows

package app

// Windows 实现：与两个 .bat 一样，通过 PowerShell 的
// [Environment]::SetEnvironmentVariable(..., 'User') 修改当前用户环境变量。
// 这样会同步写 HKCU\Environment 并广播 WM_SETTINGCHANGE，不需要自己拼注册表命令
// 或手工通知其它进程；子进程统一加隐藏窗口标志，不会闪出黑色控制台。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const userEnvCommandTimeout = 15 * time.Second

func powershellExe() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
}

func runUserEnvPowerShell(command string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), userEnvCommandTimeout)
	defer cancel()
	cmd := hideWin(exec.CommandContext(ctx, powershellExe(),
		"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", command))
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return "", errors.New("环境变量操作超时（PowerShell 无响应）")
	}
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return strings.TrimSpace(string(out)), nil
}

// readUserProxyEnv 读取当前用户(User)作用域的 HTTP_PROXY / HTTPS_PROXY。
// 不能用 os.Getenv：那读到的是 xpilot 进程启动时的继承值，不是用户最新配置。
func readUserProxyEnv() (string, string, error) {
	const command = `$ErrorActionPreference='Stop'; [pscustomobject]@{ HTTP_PROXY=[Environment]::GetEnvironmentVariable('HTTP_PROXY','User'); HTTPS_PROXY=[Environment]::GetEnvironmentVariable('HTTPS_PROXY','User') } | ConvertTo-Json -Compress`
	out, err := runUserEnvPowerShell(command)
	if err != nil {
		return "", "", err
	}
	var vals struct {
		HTTPProxy  string `json:"HTTP_PROXY"`
		HTTPSProxy string `json:"HTTPS_PROXY"`
	}
	if err := json.Unmarshal([]byte(out), &vals); err != nil {
		return "", "", fmt.Errorf("解析用户环境变量失败: %w (%s)", err, out)
	}
	return vals.HTTPProxy, vals.HTTPSProxy, nil
}

// setUserProxyEnv 把两个代理变量写入当前用户作用域；target 为空串等价于
// 删除HTTP代理环境变量.bat 里的 $target=$null。每项写后立刻回读校验，
// 与 bat 的 Check failed 逻辑一致。
func setUserProxyEnv(target string) error {
	if target != "" && target != DefaultProxyEnvValue {
		return fmt.Errorf("不支持的代理地址: %q", target)
	}
	literal := "$null"
	if target != "" {
		// target 只允许 DefaultProxyEnvValue，可直接用单引号包住，无注入风险。
		literal = "'" + target + "'"
	}
	command := fmt.Sprintf(
		`$ErrorActionPreference='Stop'; try { $target=%s; foreach($name in 'HTTP_PROXY','HTTPS_PROXY'){ if([Environment]::GetEnvironmentVariable($name,'User') -ceq $target){ continue }; [Environment]::SetEnvironmentVariable($name,$target,'User'); if([Environment]::GetEnvironmentVariable($name,'User') -cne $target){ throw ('Check failed: '+$name) } }; exit 0 } catch { Write-Host $_.Exception.Message; exit 1 }`,
		literal,
	)
	_, err := runUserEnvPowerShell(command)
	return err
}

func deleteUserProxyEnv() error {
	return setUserProxyEnv("")
}
