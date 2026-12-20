package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

var proxyListStart = regexp.MustCompile(`(?m)^[ \t]*var\s+proxyList\s*=\s*\[`)

// parsePACList 解析 PAC 脚本里的 proxyList 字符串数组，返回列表与数组起始位置。
// 仅用于首次从旧版磁盘文件迁移域名；运行期清单以数据库为准。
func parsePACList(data []byte) ([]string, int) {
	loc := proxyListStart.FindIndex(data)
	if loc == nil {
		return nil, 0
	}
	var list []string
	if err := json.NewDecoder(bytes.NewReader(data[loc[1]-1:])).Decode(&list); err != nil {
		return nil, 0
	}
	return list, loc[1]
}

func normalizePACDomain(input string) (string, error) {
	d, err := idna.Lookup.ToASCII(strings.TrimSpace(input))
	d = strings.TrimSuffix(strings.ToLower(d), ".")
	invalid := errors.New("请输入有效域名，例如 example.com，不要包含协议、端口或路径")
	if err != nil || len(d) > 253 || !strings.Contains(d, ".") || net.ParseIP(d) != nil {
		return "", invalid
	}
	for _, label := range strings.Split(d, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", invalid
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return "", invalid
			}
		}
	}
	return d, nil
}

// pacSeededKey 标记域名清单已完成初始化（区分「首次种入默认列表」与「用户清空后不再种入」）。
const pacSeededKey = "pacDomainsSeeded"

// embeddedPAC 由 main 包把内嵌的默认 PAC 注入，供首次运行时提取域名清单。
var embeddedPAC []byte

// SetEmbeddedPAC 设置内嵌默认 PAC 脚本文本（只在启动阶段调用一次）。
func SetEmbeddedPAC(data []byte) { embeddedPAC = data }

// seedPACDomains 首次运行时把域名清单种入数据库：
// 优先用户数据目录里旧版 html/pac（保留用户手工添加的域名），否则用内嵌默认 PAC。
// 只做一次，之后以数据库为唯一数据源，用户清空列表也不会被默认列表重新覆盖。
func (s *Service) seedPACDomains(baseDir string) {
	if s.reportStore == nil {
		return
	}
	if seeded, ok, err := s.reportStore.getSetting(pacSeededKey); err == nil && ok && seeded == "1" {
		return
	}

	source := "内嵌默认 PAC"
	data := embeddedPAC
	legacy := filepath.Join(baseDir, "html", "pac")
	if b, err := os.ReadFile(legacy); err == nil {
		if list, _ := parsePACList(b); list != nil {
			data = b
			source = "旧版 html/pac"
		}
	}
	list, _ := parsePACList(data)
	if list == nil {
		list = []string{}
	}
	clean := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, d := range list {
		norm, err := normalizePACDomain(d)
		if err != nil || seen[norm] {
			continue
		}
		seen[norm] = true
		clean = append(clean, norm)
	}
	if err := s.reportStore.replacePACDomains(clean); err != nil {
		fmt.Printf("写入 PAC 域名清单失败: %v\n", err)
		return
	}
	if err := s.reportStore.setSetting(pacSeededKey, "1"); err != nil {
		fmt.Printf("记录 PAC 初始化状态失败: %v\n", err)
		return
	}
	fmt.Printf("PAC 域名清单已从%s导入 xpilot.db（%d 条）\n", source, len(clean))
}

// listPACDomains 从数据库读取域名清单（按插入顺序）。
func (s *Service) listPACDomains() ([]string, error) {
	if s.reportStore == nil {
		return nil, errors.New("数据库尚未就绪")
	}
	return s.reportStore.listPACDomains()
}

// buildPAC 用数据库中的域名清单动态生成 PAC 脚本。
// 模板逻辑与 tools/pac_rewrite.js、tools/pac_equiv.js 验证过的版本一致：
// 命中 proxyList（精确或子域名）走代理，否则直连。
func buildPAC(domains []string) []byte {
	var b strings.Builder
	b.WriteString(`// xpilot PAC 规则 —— 域名白名单模式（由程序动态生成，清单保存在 xpilot.db）
//
// 判定口径（一句话）：host 命中列表里的任一条 → 走代理；否则直连。
// 匹配规则：host 与规则完全相等，或以 "." + 规则 结尾（覆盖子域名）。
//   带点是为了防后缀陷阱 —— "notgoogle.com" 不会被 "google.com" 误命中。
// 维护方式：在控制台「PAC 规则」页增删域名，改完点「刷新 PAC」或等下次自动刷新。
// 注意不要用 Array.includes() 做匹配，它只比精确相等，会漏掉子域名。

var proxy = 'PROXY 127.0.0.1:10808;DIRECT;';

var proxyList = [
`)
	for i, d := range domains {
		b.WriteString("    ")
		b.WriteString(strconv.Quote(d))
		if i < len(domains)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(`];
function FindProxyForURL(url, host) {
    host = host.toLowerCase();
    return matchAny(host, proxyList) ? proxy : "DIRECT";
}
// matchAny 判断 host 是否命中列表中的任一条。
// 只比较精确相等与「点号后缀」，与区分大小写无关（host 已转小写）。
function matchAny(host, list) {
    for (var i = 0; i < list.length; i++) {
        var rule = list[i];
        if (host === rule || host.endsWith("." + rule)) return true;
    }
    return false;
}
`)
	return []byte(b.String())
}

// addPACDomain 把新域名写入数据库清单。
func (s *Service) addPACDomain(input string) (string, error) {
	domain, err := normalizePACDomain(input)
	if err != nil {
		return "", err
	}
	if s.reportStore == nil {
		return "", errors.New("数据库尚未就绪")
	}
	added, err := s.reportStore.addPACDomainRow(domain)
	if err != nil {
		return "", err
	}
	if !added {
		return "", errors.New("域名已在列表中")
	}
	return domain, nil
}

func (s *Service) handleAddPACDomain(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Domain string `json:"domain"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": "域名格式错误"})
		return
	}
	d, err := s.addPACDomain(body.Domain)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.refreshPAC()
	writeJSON(w, map[string]any{"ok": true, "domain": d})
}
