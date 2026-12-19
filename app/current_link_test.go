package app

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestCurrentNodeLinkPersistAndRead(t *testing.T) {
	dir := t.TempDir()
	link := "vless://11111111-2222-3333-4444-555555555555@1.2.3.4:443?encryption=none&flow=xtls-rprx-vision&security=reality&sni=example.com&fp=chrome&pbk=abc&sid=1234&type=tcp#%E8%8A%82%E7%82%B9"
	if err := writeCurrentNodeLink(dir, link); err != nil {
		t.Fatalf("写入当前节点链接失败: %v", err)
	}
	if got := readCurrentNodeLink(dir); got != link {
		t.Fatalf("读回链接不一致: got %q want %q", got, link)
	}
}

// 老版本只有 config.json、没有 current-node.txt 时，状态页二维码仍要能生成。
func TestCurrentNodeLinkFromConfig(t *testing.T) {
	dir := t.TempDir()
	link := "vless://11111111-2222-3333-4444-555555555555@example.com:443?encryption=none&flow=xtls-rprx-vision&security=reality&sni=example.com&fp=chrome&pbk=pubkey&sid=abcd&type=tcp#node"
	cfg, err := buildXrayConfig(link, 10808, true, "a.log", "e.log")
	if err != nil {
		t.Fatalf("生成配置失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), cfg, 0o644); err != nil {
		t.Fatal(err)
	}
	got := readCurrentNodeLink(dir)
	if got == "" {
		t.Fatal("应从 config.json 反解出节点链接")
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("反解链接无法解析: %v", err)
	}
	if u.Scheme != "vless" || u.Hostname() != "example.com" || u.Port() != "443" {
		t.Fatalf("反解链接地址错误: %s", got)
	}
	if u.User == nil || u.User.Username() != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("反解链接用户错误: %s", got)
	}
	q := u.Query()
	want := map[string]string{
		"encryption": "none",
		"flow":       "xtls-rprx-vision",
		"security":   "reality",
		"sni":        "example.com",
		"fp":         "chrome",
		"pbk":        "pubkey",
		"sid":        "abcd",
		"type":       "tcp",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("反解链接参数 %s = %q，期望 %q（link=%s）", k, q.Get(k), v, got)
		}
	}
}
