//go:build windows

package app

// Windows 专属测试：setRegistryPAC 会真实写入 HKCU 注册表，
// 只有在 Windows 上才有意义，所以这个用例单独放在带构建标签的文件里。
// Linux 上对应的 PAC 实现走 gsettings，需要真实的 GNOME 会话才能测，
// 不适合放进常规单元测试（见 platform_linux.go）。

import (
	"strings"
	"testing"
)

func TestRegistryPAC(t *testing.T) {
	setRegistryPAC(DefaultPacMain+"?stale", "")
	got := readPacURL()
	if !strings.HasPrefix(got, DefaultPacMain+"?") || strings.Contains(got, "stale") {
		t.Fatalf("AutoConfigURL 读回 %q，应为主 PAC 地址 + 新随机参数", got)
	}
	setRegistryPAC(DefaultPacMain, "")
	got = readPacURL()
	if !strings.HasPrefix(got, DefaultPacMain+"?") {
		t.Fatalf("AutoConfigURL 读回 %q", got)
	}
	t.Logf("注册表 PAC 读写正常，当前指向: %s", got)
}
