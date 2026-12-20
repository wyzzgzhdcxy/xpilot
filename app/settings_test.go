package app

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSQLiteSettings(t *testing.T) {
	t.Setenv(envWebListen, "")
	t.Setenv(envWebToken, "")
	dir := t.TempDir()
	legacy := filepath.Join(dir, "config", "xpilot.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte(`{"proto":"","top":11,"tcpTest":false,"subscribeURLs":["one","two"],"webToken":"legacy-value"}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := NewService(dir)
	defer s.reportStore.Close()
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("旧文件未清理")
	}
	if s.cfg.Top != 11 || s.cfg.Proto != "all" || s.cfg.TCPTest || s.cfg.WebToken != "legacy-value" || s.cfg.Workers != 10 {
		t.Fatal("迁移后参数或默认值错误")
	}
	h := s.WebHandler()
	request := func(method, path, body string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec.Body.String()
	}
	if !strings.Contains(request("GET", "/api/file?name=xpilot", ""), `"ok":false`) {
		t.Fatal("旧参数文件接口仍可用")
	}
	if !strings.Contains(request("POST", "/api/config", `{"webListen":"0.0.0.0","workers":17,"webToken":"ignored","probeLossFull":0.076}`), `"ok":true`) {
		t.Fatal("保存失败")
	}
	if s.pacCfg.WebListen != "127.0.0.1" || s.cfg.WebToken != "legacy-value" {
		t.Fatal("不应修改运行中的监听配置或令牌")
	}
	for _, bad := range []string{`{"webListen":"invalid"}`, `{"proto":"ss"}`, `{"workers":0,"subscribeURLs":["changed"]}`} {
		if !strings.Contains(request("POST", "/api/config", bad), `"ok":false`) {
			t.Fatal("接受了非法参数", bad)
		}
	}
	if _, err := s.reportStore.db.Exec("UPDATE settings SET value='8' WHERE key='top'"); err != nil {
		t.Fatal(err)
	}
	got := request("GET", "/api/config", "")
	if strings.Contains(got, "webToken") || !strings.Contains(got, `"top":8`) || s.cfg.SubscribeURLs[0] != "one" {
		t.Fatal("读取参数异常")
	}
	want := s.cfg
	if _, err := s.reportStore.db.Exec("PRAGMA query_only=ON"); err != nil {
		t.Fatal(err)
	}
	if err := s.updateConfig(json.RawMessage(`{"top":16}`)); err == nil || s.cfg.Top != 8 {
		t.Fatal("写入失败时不能更改内存配置")
	}
	if err := s.reportStore.Close(); err != nil {
		t.Fatal(err)
	}
	restarted := NewService(dir)
	defer restarted.reportStore.Close()
	if !reflect.DeepEqual(restarted.cfg, want) || restarted.cfg.Workers != 17 || restarted.cfg.ProbeLossFull != 0.076 || restarted.pacCfg.WebListen != "0.0.0.0" {
		t.Fatal("重启后配置不一致")
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("重新生成旧文件")
	}
}

func TestMigrateSingleRowSettings(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenReportStore(filepath.Join(dir, "reports.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	db := store.db
	_, err = db.Exec(`CREATE TABLE settings (id INTEGER PRIMARY KEY CHECK(id=1),
        proto, country, subscribe_urls, default_node_link, top_count, download_size_mb,
        download_timeout_sec, max_latency_ms, select_interval_min, server_url, latency_url,
        workers, tcp_test, probe_latency_fast_ms, probe_loss_fast, probe_latency_full_ms,
        probe_loss_full, probe_min_speed_bps, web_listen, lan_pac, pac_token);
        INSERT INTO settings VALUES (1,'all','jp','["one","two"]','node',7,15,62,950,40,
        'speed','latency',12,0,120,0.015,370,0.072,3145728,'127.0.0.1',1,'legacy-value')`)
	if err != nil {
		t.Fatal(err)
	}
	want := appConfig{
		Proto: "all", Country: "jp", SubscribeURLs: []string{"one", "two"}, DefaultNodeLink: "node",
		Top: 7, DownloadSizeMB: 15, DownloadTimeoutS: 62, MaxLatencyMS: 950, SelectIntervalMin: 40,
		ServerURL: "speed", LatencyURL: "latency", Workers: 12, TCPTest: false, ProbeLatencyFastMs: 120,
		ProbeLossFast: 0.015, ProbeLatencyFullMs: 370, ProbeLossFull: 0.072, ProbeMinSpeedBps: 3145728,
		WebListen: "127.0.0.1", LanPAC: true, WebToken: "legacy-value",
	}
	for i := 0; i < 2; i++ {
		got, err := store.initConfig(dir)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("第 %d 次初始化参数不一致: %v", i+1, err)
		}
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM settings").Scan(&count); err != nil || count != 21 {
			t.Fatalf("参数数量 %d: %v", count, err)
		}
	}
	for key, wantValue := range map[string]string{"proto": "all", "top": "7", "lanPac": "true", "probeLossFast": "0.015", "subscribeURLs": `["one","two"]`} {
		var value string
		if err := db.QueryRow("SELECT value FROM settings WHERE key=?", key).Scan(&value); err != nil || value != wantValue {
			t.Fatalf("键 %s 保存格式错误: %v", key, err)
		}
	}
	if err := store.savePACToken("changed"); err != nil {
		t.Fatal(err)
	}
	want.WebToken = "changed"
	if _, err := db.Exec(`CREATE TRIGGER prevent_update BEFORE UPDATE ON settings
        WHEN NEW.key='top' BEGIN SELECT RAISE(ABORT,'test'); END`); err != nil {
		t.Fatal(err)
	}
	changed := want
	changed.Top = 14
	changed.Country = "us"
	if err := store.saveConfig(changed); err == nil {
		t.Fatal("写入应失败")
	}
	if got, err := store.readConfig(); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("保存失败未回滚: %v", err)
	}
}

func TestInvalidLegacyRowPreserved(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenReportStore(filepath.Join(dir, "reports.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.db.Exec("CREATE TABLE settings(id INTEGER PRIMARY KEY," + legacySettingsColumns + "); INSERT INTO settings(id,proto) VALUES(1,'all')"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.initConfig(dir); err == nil {
		t.Fatal("不应迁移无法读取的旧参数")
	}
	var proto string
	if err := store.db.QueryRow("SELECT proto FROM settings WHERE id=1").Scan(&proto); err != nil || proto != "all" {
		t.Fatal("迁移失败后原表应保持不变")
	}
}

func TestSettingsFirstRun(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenReportStore(filepath.Join(dir, "reports.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	path := filepath.Join(dir, "xpilot.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.initConfig(dir); err == nil {
		t.Fatal("错误文件不应被导入")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal("错误文件应保留", err)
	}
	if _, err := store.initConfig(dir); err != nil {
		t.Fatal(err)
	}
	c, err := store.readConfig()
	if err != nil || !reflect.DeepEqual(c, defaultConfig()) {
		t.Fatal("默认参数未正确持久化", err)
	}
}

func TestAddPACDomain(t *testing.T) {
	s := &Service{htmlDir: t.TempDir()}
	path := filepath.Join(s.htmlDir, "pac")
	data, err := os.ReadFile("../html/pac")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	before, pos := parsePACList(data)
	if len(before) == 0 {
		t.Fatal("未识别内嵌 PAC")
	}
	d, err := s.addPACDomain(" TeSt-New.Example. ")
	if err != nil || d != "test-new.example" {
		t.Fatal(d, err)
	}
	for _, input := range []string{"TEST-new.EXAMPLE", "", "example.com:80", "https://example.com", "1.2.3.4", "a..b", "localhost", "x.example\";", "*.test.com", "-a.com"} {
		if _, err := s.addPACDomain(input); err == nil {
			t.Errorf("不应接受 %q", input)
		}
	}
	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := parsePACList(updated)
	if len(list) != len(before)+1 || list[0] != d || !reflect.DeepEqual(list[1:], before) || !strings.HasSuffix(string(updated), string(data[pos:])) {
		t.Fatal("PAC 脚本或已有域名被破坏")
	}
	if err := os.WriteFile(path, []byte(defaultPacScript), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.addPACDomain("a.test"); err == nil {
		t.Fatal("不应更改自定义脚本")
	}
	if got, _ := os.ReadFile(path); string(got) != defaultPacScript {
		t.Fatal("改写了自定义脚本")
	}
	rec := httptest.NewRecorder()
	s.pacMux().ServeHTTP(rec, httptest.NewRequest("POST", "/api/pac-domain", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatal("PAC 接口对外开放")
	}
}

func TestProtocolAll(t *testing.T) {
	vmess := "vmess://" + base64.StdEncoding.EncodeToString([]byte(`{"add":"127.0.0.1","port":"443","id":"11111111-2222-3333-4444-555555555555","ps":"VMess","net":"ws","tls":"tls","path":"/path"}`))
	for _, link := range []string{vmess, "trojan://example@127.0.0.1:443#node", "ss://YWVzLTI1Ni1nY206dGVzdA==@127.0.0.1:443#test"} {
		if matchProto(link, "vless") || !matchProto(link, "all") || protoName("all") != "全部" {
			t.Fatal("协议过滤错误")
		}
		n, err := startTestNode(link)
		if err != nil {
			t.Fatal(err)
		}
		stopTestNode(n)
		dir := t.TempDir()
		cfg, err := buildXrayConfig(link, 12345, false, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "config.json"), cfg, 0600); err != nil {
			t.Fatal(err)
		}
		if err := writeCurrentNodeLink(dir, link); err != nil {
			t.Fatal(err)
		}
		if currentNodeAddr(dir) != "127.0.0.1:443" || readCurrentNodeLink(dir) != link {
			t.Fatal("当前节点恢复错误")
		}
	}
	if !matchProto("other://example.com:443", "all") || !matchProto("VLESS://example.com:443", "vless") {
		t.Fatal("不应移除匹配的节点")
	}
}
