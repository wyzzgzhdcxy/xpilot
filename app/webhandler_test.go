package app

// WebHandler 是 Wails v3 桌面窗口的资产入口：它必须和浏览器访问 6001 时
// 提供同一套页面/静态资源，否则桌面窗口会出现「页面打不开、图标 404」。
// 这里用 httptest 直接验证同源路由，不依赖 Wails 运行时。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestWebHandlerServesVueAndPWA(t *testing.T) {
	dir := t.TempDir()
	htmlDir := filepath.Join(dir, "html")
	webDir := filepath.Join(dir, "web")
	for _, d := range []string{htmlDir, filepath.Join(webDir, "assets")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"manifest.webmanifest": `{"name":"xpilot"}`,
		"icon-192.png":         "not-a-real-png",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(htmlDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	index := `<!DOCTYPE html><html><body><div id="app">xpilot vue</div></body></html>`
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte(index), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "assets", "app.js"), []byte("console.log('ok')"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := &Service{baseDir: dir, htmlDir: htmlDir, webFS: os.DirFS(webDir)}
	srv := httptest.NewServer(s.WebHandler())
	defer srv.Close()

	tests := []struct {
		path     string
		code     int
		contains string
	}{
		{"/", http.StatusOK, "xpilot vue"},
		{"/some/spa/route", http.StatusOK, "xpilot vue"},
		{"/assets/app.js", http.StatusOK, "console.log"},
		{"/manifest.webmanifest", http.StatusOK, "xpilot"},
		{"/icons/icon-192.png", http.StatusOK, ""},
		{"/icons/nope.png", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		resp, err := http.Get(srv.URL + tt.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tt.path, err)
		}
		body := make([]byte, 4096)
		n, _ := resp.Body.Read(body)
		resp.Body.Close()
		if resp.StatusCode != tt.code {
			t.Errorf("GET %s: status=%d, want %d", tt.path, resp.StatusCode, tt.code)
		}
		if tt.contains != "" && !strings.Contains(string(body[:n]), tt.contains) {
			t.Errorf("GET %s: body=%q, want contains %q", tt.path, string(body[:n]), tt.contains)
		}
	}
}

func TestPACRequestHostTreatsWailsHostAsLocal(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://wails.localhost/pac", nil)
	if got := pacRequestHost(req); got != "" {
		t.Errorf("wails.localhost 应按本机处理（返回空串），got %q", got)
	}
	req = httptest.NewRequest(http.MethodGet, "http://192.168.1.10:6001/pac", nil)
	if got := pacRequestHost(req); got != "192.168.1.10" {
		t.Errorf("局域网 Host 应返回原主机名，got %q", got)
	}
}

// TestAccessLogSnapshot 验证桌面窗口轮询用的访问日志快照端点：
// 返回末尾若干条、新纪录在前，彻底避开 Windows Wails 资产服务无法承载 SSE 的问题。
func TestAccessLogSnapshot(t *testing.T) {
	dir := t.TempDir()
	content := "2026/12/19 14:57:20.609899 from 127.0.0.1:52400 accepted //edge.microsoft.com:443 [mixed-in >> proxy]\n" +
		"2026/12/19 14:57:21.000000 from 127.0.0.1:50001 accepted tcp:example.com:443 [mixed-in >> direct]\n"
	if err := os.WriteFile(filepath.Join(dir, "xpilot-access.log"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Service{LogDir: dir}
	srv := httptest.NewServer(s.newMux())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/access-log")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want 200", resp.StatusCode)
	}
	var rows [][]string
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		t.Fatalf("解析访问日志 JSON 失败: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%d, want 2", len(rows))
	}
	if rows[0][2] != "example.com:443" || rows[0][3] != "direct" {
		t.Errorf("最新一条应在最前且走向为 direct，got %v", rows[0])
	}
	if rows[1][2] != "edge.microsoft.com:443" || rows[1][3] != "proxy" {
		t.Errorf("较早一条解析错误，got %v", rows[1])
	}
}

// TestPACOnlyRoutes 验证 6001 端口的处理器只提供 /pac，不再暴露控制台页面与接口。
func TestPACOnlyRoutes(t *testing.T) {
	dir := t.TempDir()
	htmlDir := filepath.Join(dir, "html")
	if err := os.MkdirAll(htmlDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pac := "var proxy = 'PROXY 127.0.0.1:10808;DIRECT;';\n"
	if err := os.WriteFile(filepath.Join(htmlDir, "pac"), []byte(pac), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Service{baseDir: dir, htmlDir: htmlDir}
	srv := httptest.NewServer(s.pacMux())
	defer srv.Close()

	tests := []struct {
		path     string
		code     int
		contains string
	}{
		{"/pac", http.StatusOK, "PROXY 127.0.0.1:10808"},
		{"/", http.StatusNotFound, ""},
		{"/api/config", http.StatusNotFound, ""},
		{"/manifest.webmanifest", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		resp, err := http.Get(srv.URL + tt.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tt.path, err)
		}
		body := make([]byte, 4096)
		n, _ := resp.Body.Read(body)
		resp.Body.Close()
		if resp.StatusCode != tt.code {
			t.Errorf("GET %s: status=%d, want %d", tt.path, resp.StatusCode, tt.code)
		}
		if tt.contains != "" && !strings.Contains(string(body[:n]), tt.contains) {
			t.Errorf("GET %s: body=%q, want contains %q", tt.path, string(body[:n]), tt.contains)
		}
	}
}

// TestReportsAPI 验证桌面窗口读取 SQLite 选点报告的接口。
func TestReportsAPI(t *testing.T) {
	store, err := OpenReportStore(filepath.Join(t.TempDir(), "reports.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now()
	id, err := store.Save(reportView{
		Started: now.Add(-10 * time.Second), Finished: now, DurationSec: 10,
		Proto: "vless", OK: true, Winner: "节点甲", TotalRaw: 2, Deduped: 2, TCPPassed: 1, Verified: 1,
		Nodes: []reportNodeView{{Name: "节点甲", Winner: true, XrayTested: true, LatencyOK: true, LatencyMs: 88}},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{reportStore: store}
	srv := httptest.NewServer(s.newMux())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/reports")
	if err != nil {
		t.Fatal(err)
	}
	var listResp struct {
		OK      bool            `json:"ok"`
		Reports []reportSummary `json:"reports"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !listResp.OK || len(listResp.Reports) != 1 || listResp.Reports[0].ID != id || listResp.Reports[0].Winner != "节点甲" {
		t.Fatalf("报告列表不符: %+v", listResp)
	}

	resp, err = http.Get(srv.URL + "/api/report?id=" + strconv.FormatInt(id, 10))
	if err != nil {
		t.Fatal(err)
	}
	var detail struct {
		OK     bool       `json:"ok"`
		Report reportView `json:"report"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !detail.OK || detail.Report.Winner != "节点甲" || len(detail.Report.Nodes) != 1 || detail.Report.Nodes[0].LatencyMs != 88 {
		t.Fatalf("报告详情不符: %+v", detail)
	}

	resp, err = http.Get(srv.URL + "/api/report?id=999999")
	if err != nil {
		t.Fatal(err)
	}
	var missing struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&missing); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if missing.OK || missing.Error == "" {
		t.Fatalf("不存在的报告应返回 ok:false，got %+v", missing)
	}
}
