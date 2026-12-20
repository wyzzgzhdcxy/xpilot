package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/net/idna"
)

var proxyListStart = regexp.MustCompile(`(?m)^[ \t]*var\s+proxyList\s*=\s*\[`)

// 只识别标准字符串数组，不执行或重写用户自定义的 PAC 脚本。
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

func (s *Service) addPACDomain(input string) (string, error) {
	domain, err := normalizePACDomain(input)
	if err != nil {
		return "", err
	}
	s.pacMu.Lock()
	defer s.pacMu.Unlock()
	path := filepath.Join(s.htmlDir, "pac")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	list, pos := parsePACList(data)
	if list == nil {
		return "", errors.New("当前 PAC 未找到可编辑的 proxyList 数组")
	}
	for _, existing := range list {
		if strings.EqualFold(existing, domain) {
			return "", errors.New("域名已在列表中")
		}
	}
	newline := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		newline = "\r\n"
	}
	line := newline + `    "` + domain + `"`
	if len(list) > 0 {
		line += ","
	}
	// 在同一目录写好临时文件后替换，避免读取到半份脚本。
	f, err := os.CreateTemp(s.htmlDir, ".pac-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(bytes.Join([][]byte{data[:pos], []byte(line), data[pos:]}, nil))
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	return domain, os.Rename(f.Name(), path)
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
