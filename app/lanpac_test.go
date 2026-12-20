package app

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// 手机走 PAC 时，PAC 里的代理地址必须从 127.0.0.1:10808 改写成电脑的局域网 IP:10808；
// 本机访问则保持 127.0.0.1 不变。否则手机上 127.0.0.1 指向手机自己，必然连不上。
func TestRewritePACForRequest(t *testing.T) {
	const src = "var proxy = 'PROXY 127.0.0.1:10808;DIRECT;';\n"
	cases := []struct {
		name string
		host string
		want string
	}{
		{"本机 127.0.0.1 原样", "127.0.0.1:6001", src},
		{"本机 localhost 原样", "localhost:6001", src},
		{"局域网 IP 改写", "192.168.31.61:6001", "var proxy = 'PROXY 192.168.31.61:10808;DIRECT;';\n"},
		{"局域网主机名改写", "my-pc.local:6001", "var proxy = 'PROXY my-pc.local:10808;DIRECT;';\n"},
		{"非法 Host 原样", "evil;host:6001", src},
		{"空 Host 原样", "", src},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://example/pac", nil)
			r.Host = c.host
			got := string(rewritePACForRequest([]byte(src), r))
			if got != c.want {
				t.Errorf("Host=%q\n got: %q\nwant: %q", c.host, got, c.want)
			}
		})
	}
}

// lancPACOnly：局域网来源只能取 /pac，控制台页面和 API 仍只允许本机访问。
func TestLanPACOnly(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	lan := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	lan.RemoteAddr = "192.168.31.77:55555"

	rec := httptest.NewRecorder()
	lanPACOnly(ok).ServeHTTP(rec, lan)
	if rec.Code != http.StatusForbidden {
		t.Errorf("局域网访问 /api/config 应 403，得到 %d", rec.Code)
	}

	pac := httptest.NewRequest(http.MethodGet, "/pac", nil)
	pac.RemoteAddr = "192.168.31.77:55555"
	rec = httptest.NewRecorder()
	lanPACOnly(ok).ServeHTTP(rec, pac)
	if rec.Code != http.StatusOK {
		t.Errorf("局域网访问 /pac 应 200，得到 %d", rec.Code)
	}

	local := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	local.RemoteAddr = "127.0.0.1:55555"
	rec = httptest.NewRecorder()
	lanPACOnly(ok).ServeHTTP(rec, local)
	if rec.Code != http.StatusOK {
		t.Errorf("本机访问 /api/config 应 200，得到 %d", rec.Code)
	}
}

// pacHandler 端到端：动态生成的 PAC 按请求 Host 返回不同代理地址。
func TestPacHandlerRewritesForLAN(t *testing.T) {
	dir := t.TempDir()
	s := &Service{htmlDir: dir, reportStore: mustStore(t, dir)}
	h := s.pacHandler()

	req := httptest.NewRequest(http.MethodGet, "http://192.168.31.61:6001/pac?t=1", nil)
	req.Host = "192.168.31.61:6001"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "192.168.31.61:10808") {
		t.Errorf("局域网 PAC 应改写为局域网 IP，实际: %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:6001/pac?t=1", nil)
	req.Host = "127.0.0.1:6001"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "127.0.0.1:10808") {
		t.Errorf("本机 PAC 应保持 127.0.0.1，实际: %s", rec.Body.String())
	}
}

// mustStore 给测试构造一个带空域名清单的 Store。
func mustStore(t *testing.T, dir string) *ReportStore {
	t.Helper()
	store, err := OpenReportStore(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestLanPacURLsDisabledByDefault(t *testing.T) {
	s := &Service{cfg: appConfig{WebListen: "127.0.0.1"}}
	if urls := s.lanPacURLs(); len(urls) != 0 {
		t.Errorf("未开启 lanPac 且只监听回环时不应给出局域网 PAC 地址: %v", urls)
	}
}
