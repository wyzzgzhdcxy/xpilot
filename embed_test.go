package main

// 内嵌资源的完整性测试。
//
// 为什么需要这条测试：//go:embed 的文件清单是手写的字符串列表，
// 而 app 包的 embeddedFiles 是另一份独立的列表。两边只要有一处漏写，
// 编译照样通过（embed 只是少内嵌了一个文件），但程序启动时那个资源就**静默缺失**。
//
// 所以这里直接对着 embeddedFS 点名检查，把这类错误挡在构建期。

import (
	"io"
	"regexp"
	"strings"
	"testing"

	"xpilot/app"
)

// requiredEmbedded 是运行必需的内嵌资源。
// 其中 pac、geoip.dat、geosite.dat 缺失时释放到用户数据目录；
// icon-512.png 仅在内存中供桌面托盘使用，不释放到磁盘。
var requiredEmbedded = []string{
	"html/pac",
	"html/geoip.dat",
	"html/geosite.dat",
	"html/icon-512.png",
}

func TestFrontendEmbedded(t *testing.T) {
	f, err := frontendDist.Open("frontend/dist/index.html")
	if err != nil {
		t.Errorf("前端构建产物缺失 frontend/dist/index.html: %v（先执行 npm run build）", err)
		return
	}
	defer f.Close()
	html, _ := io.ReadAll(f)
	// index.html 引用的哈希 JS/CSS 必须和产物一起内嵌，否则页面加载时会 404。
	for _, m := range regexp.MustCompile(`(?:src|href)="(/assets/[^"]+)"`).FindAllStringSubmatch(string(html), -1) {
		name := "frontend/dist/" + strings.TrimPrefix(m[1], "/")
		if _, err := frontendDist.Open(name); err != nil {
			t.Errorf("index.html 引用的 %s 未内嵌: %v（先执行 npm run build）", m[1], err)
		}
	}
}

func TestEmbeddedAssetsPresent(t *testing.T) {
	for _, name := range requiredEmbedded {
		f, err := embeddedFS.Open(name)
		if err != nil {
			t.Errorf("内嵌资源缺失 %s: %v（检查 main.go 的 //go:embed 清单）", name, err)
			continue
		}
		f.Close()
	}
}

// TestEmbeddedCoversReleaseList 验证 //go:embed 覆盖了 app 包要释放的全部文件。
//
// 这条比上一个更强：它直接拿 app 包的释放清单来比对，
// 以后往 embeddedFiles 里加新文件却忘了改 //go:embed，会立刻在这里报错。
func TestEmbeddedCoversReleaseList(t *testing.T) {
	for _, name := range app.EmbeddedFileNames() {
		path := "html/" + name
		if _, err := embeddedFS.Open(path); err != nil {
			t.Errorf("app 要释放 %s，但 //go:embed 里没有它: %v（检查 main.go 的 //go:embed 清单）", name, err)
		}
	}
}
