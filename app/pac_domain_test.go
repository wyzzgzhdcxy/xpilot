package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 测试环境与 main 包保持一致：默认 PAC 由内嵌资源注入。
func TestMain(m *testing.M) {
	data, err := os.ReadFile("../html/pac")
	if err == nil {
		SetEmbeddedPAC(data)
	}
	os.Exit(m.Run())
}

// 首次启动优先迁移用户数据目录里的旧版 pac（保留用户手工添加的域名），
// 并且只迁移一次；之后数据库是唯一数据源。
func TestSeedPACDomainsFromLegacy(t *testing.T) {
	dir := t.TempDir()
	htmlDir := filepath.Join(dir, "html")
	if err := os.MkdirAll(htmlDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := "// 旧版用户 pac\nvar proxy = 'PROXY 127.0.0.1:10808;DIRECT;';\nvar proxyList = [\n    \"legacy.example\",\n    \"kept.example\"\n];\n"
	if err := os.WriteFile(filepath.Join(htmlDir, "pac"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	s := NewService(dir)
	defer s.reportStore.Close()
	got, err := s.listPACDomains()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "legacy.example" || got[1] != "kept.example" {
		t.Fatalf("旧版域名未迁移: %v", got)
	}

	// 用户改磁盘文件不应影响数据库（磁盘不再是数据源）。
	if err := os.WriteFile(filepath.Join(htmlDir, "pac"), []byte("var proxyList = [\"changed.example\"];"), 0o644); err != nil {
		t.Fatal(err)
	}
	got2, _ := s.listPACDomains()
	if len(got2) != 2 || got2[0] != "legacy.example" {
		t.Fatalf("磁盘文件改动不应影响清单: %v", got2)
	}
}

// /api/file?name=pac 返回动态生成的脚本，format=domains 返回数据库中的域名列表。
func TestPACFileViewFromDB(t *testing.T) {
	dir := t.TempDir()
	s := NewService(dir)
	defer s.reportStore.Close()
	if _, err := s.addPACDomain("view.example"); err != nil {
		t.Fatal(err)
	}

	h := s.WebHandler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/file?name=pac", nil))
	var raw struct {
		OK      bool   `json:"ok"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if !raw.OK || !strings.Contains(raw.Content, `"view.example"`) {
		t.Fatalf("动态 PAC 内容错误: %s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/file?name=pac&format=domains", nil))
	var parsed struct {
		OK      bool     `json:"ok"`
		Domains []string `json:"domains"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if !parsed.OK || len(parsed.Domains) == 0 || parsed.Domains[len(parsed.Domains)-1] != "view.example" {
		t.Fatalf("域名清单错误: %s", rec.Body.String())
	}
}

func TestBuildPACEmptyList(t *testing.T) {
	pac := string(buildPAC(nil))
	for _, snippet := range []string{"var proxyList = [", "];", "function FindProxyForURL", "return matchAny(host, proxyList) ? proxy : \"DIRECT\";"} {
		if !strings.Contains(pac, snippet) {
			t.Errorf("空清单 PAC 缺少 %q", snippet)
		}
	}
}
