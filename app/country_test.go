package app

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/xtls/xray-core/common/geodata"
	"google.golang.org/protobuf/proto"
)

func vlessAt(hostPort, name string) string {
	return "vless://11111111-2222-3333-4444-555555555555@" + hostPort + "?security=none&type=tcp#" + url.PathEscape(name)
}

func vlessNamed(name string) string {
	return vlessAt("1.2.3.4:443", name)
}

func TestMatchCountry(t *testing.T) {
	tests := []struct {
		name    string
		country string
		want    bool
	}{
		{"🇺🇸美国凤凰城1号", CountryUS, true},
		{"🇺🇸美国凤凰城1号", CountryJP, false},
		{"🇺🇸洛杉矶", CountryUS, true},
		{"US01-Los Angeles", CountryUS, true},
		{"United States Node", CountryUS, true},
		{"🇯🇵AWS日本1号", CountryJP, true},
		{"🇯🇵AWS日本1号", CountryUS, false},
		{"JP-Tokyo", CountryJP, true},
		{"Japan Osaka", CountryJP, true},
		{"🇹🇼台湾", CountryUS, false},
		{"🇹🇼台湾", CountryJP, false},
		{"🇭🇰香港HKBN", CountryJP, false},
		{"Russia Node", CountryUS, false},
		{"Cyprus Node", CountryUS, false},
		{"任意节点", CountryAll, true},
		{"任意节点", "", true},
	}
	for _, tt := range tests {
		if got := matchCountry(vlessNamed(tt.name), tt.country); got != tt.want {
			t.Errorf("matchCountry(%q, %q) = %v, want %v", tt.name, tt.country, got, tt.want)
		}
	}
}

func TestCountryConfigValidation(t *testing.T) {
	cfg := defaultConfig()
	if cfg.Country != CountryAll {
		t.Fatalf("默认国家筛选 = %q，期望 %q", cfg.Country, CountryAll)
	}
	for _, v := range []string{"", "all", "us", "jp", "US", " JP "} {
		cfg.Country = v
		if bad := validateConfig(cfg); bad != "" {
			t.Errorf("国家筛选 %q 应合法，got %q", v, bad)
		}
	}
	cfg.Country = "uk"
	if bad := validateConfig(cfg); bad == "" {
		t.Error("未知国家筛选应被 validateConfig 拒绝")
	}
}

// 名称判断不出国家时，通过 DNS 解析 + 本地 geoip.dat 查询归属国家。
func TestCountryMatcherIPFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "geoip.dat")
	list := &geodata.GeoIPList{Entry: []*geodata.GeoIP{
		{Code: "us", Cidr: []*geodata.CIDR{{Ip: net.ParseIP("8.8.8.0").To4(), Prefix: 24}}},
		{Code: "jp", Cidr: []*geodata.CIDR{{Ip: net.ParseIP("9.9.9.0").To4(), Prefix: 24}}},
	}}
	data, err := proto.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	m := newCountryMatcher(path)
	m.lookupIP = func(_ context.Context, host string) ([]netip.Addr, error) {
		switch host {
		case "us.example.com":
			return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
		case "jp.example.com":
			return []netip.Addr{netip.MustParseAddr("9.9.9.9")}, nil
		default:
			return nil, errors.New("no such host")
		}
	}

	ipUS := vlessAt("8.8.8.8:443", "节点A")
	if !m.MatchLink(ipUS, CountryUS) || m.MatchLink(ipUS, CountryJP) {
		t.Error("IP 8.8.8.8 应判断为美国节点")
	}
	domainUS := vlessAt("us.example.com:443", "节点B")
	if !m.MatchLink(domainUS, CountryUS) {
		t.Error("域名 us.example.com 解析到美国 IP 后应判断为美国节点")
	}
	domainJP := vlessAt("jp.example.com:443", "节点C")
	if !m.MatchLink(domainJP, CountryJP) || m.MatchLink(domainJP, CountryUS) {
		t.Error("域名 jp.example.com 应判断为日本节点")
	}
	// 名称已明确标注香港，即使 IP 属于美国也不能被当成美国节点（CDN 场景）。
	nameHK := vlessAt("8.8.8.8:443", "🇭🇰香港HKBN")
	if m.MatchLink(nameHK, CountryUS) {
		t.Error("名称标注香港的节点不应因 IP 归属被判断为美国节点")
	}

	kept, removed := m.FilterLinks([]string{ipUS, domainUS, nameHK, domainJP}, CountryUS)
	if len(kept) != 2 || removed != 2 {
		t.Fatalf("美国筛选后应保留 2 个、移除 2 个，got kept=%d removed=%d", len(kept), removed)
	}
}
