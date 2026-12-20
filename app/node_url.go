package app

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// 统一分享链接的地址、显示名和传输参数，选点、测速和落地使用同一个解析结果。
func parseNodeURL(link string) (*url.URL, error) {
	scheme, payload, _ := strings.Cut(link, "://")
	var u *url.URL
	var err error
	switch strings.ToLower(scheme) {
	case "vmess":
		u, err = vmessURL(payload)
	case "ss":
		u, err = shadowsocksURL(payload)
	default:
		u, err = url.Parse(link)
	}
	if err != nil || u == nil || u.Hostname() == "" {
		return nil, fmt.Errorf("无法解析节点链接")
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port == 0 {
		return nil, fmt.Errorf("节点端口无效")
	}
	return u, nil
}

func vmessURL(payload string) (*url.URL, error) {
	raw, fragment, _ := strings.Cut(payload, "#")
	b, ok := b64Decode(raw)
	var v struct {
		Add, ID, PS, Net, TLS, SNI, FP, Host, Path, Scy string
		Port                                            json.Number
	}
	if !ok || json.Unmarshal(b, &v) != nil || v.ID == "" {
		return nil, fmt.Errorf("VMess 链接无效")
	}
	q := url.Values{"type": {v.Net}, "security": {v.TLS}, "sni": {v.SNI}, "fp": {v.FP},
		"host": {v.Host}, "path": {v.Path}, "scy": {v.Scy}}
	if v.Net == "grpc" {
		q.Set("serviceName", v.Path)
	}
	if fragment != "" {
		v.PS, _ = url.PathUnescape(fragment)
	}
	return &url.URL{Scheme: "vmess", Host: net.JoinHostPort(strings.Trim(v.Add, "[]"), v.Port.String()),
		User: url.User(v.ID), RawQuery: q.Encode(), Fragment: v.PS}, nil
}

// 兼容 SIP002 及旧版整段 base64 编码。
func shadowsocksURL(payload string) (*url.URL, error) {
	raw, fragment, _ := strings.Cut(payload, "#")
	raw, query, _ := strings.Cut(raw, "?")
	if !strings.Contains(raw, "@") {
		b, _ := b64Decode(raw)
		raw = string(b)
	}
	at := strings.LastIndexByte(raw, '@')
	if at <= 0 {
		return nil, fmt.Errorf("Shadowsocks 链接无效")
	}
	auth, err := url.PathUnescape(raw[:at])
	if err != nil {
		return nil, err
	}
	if b, ok := b64Decode(auth); ok {
		auth = string(b)
	}
	method, password, _ := strings.Cut(auth, ":")
	if method == "" || password == "" {
		return nil, fmt.Errorf("Shadowsocks 参数无效")
	}
	name, _ := url.PathUnescape(fragment)
	return &url.URL{Scheme: "ss", Host: strings.TrimSuffix(raw[at+1:], "/"),
		User: url.UserPassword(method, password), RawQuery: query, Fragment: name}, nil
}
