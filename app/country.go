package app

// 节点国家/地区筛选。
//
// 配置值：all（全部）/ us（美国）/ jp（日本）。
// 判断顺序：
//  1. 节点名称里的国旗 / 国家名 / 常见城市名（名称已明确标注国家时以名称为准）；
//  2. 名称没有国家信息时，解析节点服务器域名为 IP，再用本地 geoip.dat 查询归属国家；
//  3. 仍无法判断的节点在 us / jp 筛选下会被移除。
//
// 不调用任何在线 IP 查询服务，离线也能工作。

import (
	"context"
	"net"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"go4.org/netipx"

	"github.com/xtls/xray-core/common/geodata"
	"google.golang.org/protobuf/proto"
)

const (
	CountryAll = "all"
	CountryUS  = "us"
	CountryJP  = "jp"
)

// 国家英文代号/全称用单词边界匹配，避免 "Russia" 命中 us、"Cyprus" 等误判。
var (
	usCountryRe = regexp.MustCompile(`(?i)(^|[^a-z])(us|usa|united[ _-]?states|america)([^a-z]|$)`)
	jpCountryRe = regexp.MustCompile(`(?i)(^|[^a-z])(jp|japan)([^a-z]|$)`)
)

func validCountryFilter(c string) bool {
	switch strings.ToLower(strings.TrimSpace(c)) {
	case CountryAll, CountryUS, CountryJP, "":
		return true
	default:
		return false
	}
}

func normalizeCountry(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	if c == "" {
		return CountryAll
	}
	return c
}

func countryLabel(c string) string {
	switch normalizeCountry(c) {
	case CountryUS:
		return "美国"
	case CountryJP:
		return "日本"
	default:
		return "全部"
	}
}

var usKeywords = []string{
	"美国", "美國", "🇺🇸",
	"洛杉矶", "圣何塞", "纽约", "西雅图", "芝加哥", "达拉斯", "凤凰城",
	"硅谷", "迈阿密", "休斯顿", "波特兰", "亚特兰大", "华盛顿", "拉斯维加斯",
	"费城", "波士顿", "美西", "美东", "圣弗朗西斯科", "旧金山",
}

var jpKeywords = []string{
	"日本", "🇯🇵",
	"东京", "大阪", "名古屋", "埼玉", "千叶", "北海道", "福冈", "冲绳",
	"横滨", "神户", "京都", "东京都",
}

// 这些关键词说明节点名称已经明确指向其它国家/地区；不能再使用 IP 归属地兜底，
// 否则常见 CDN（Cloudflare 等）节点会被误判成美国节点。
var otherCountryKeywords = []string{
	"香港", "澳门", "台湾", "新加坡", "韩国", "朝鲜", "英国", "德国", "法国",
	"加拿大", "澳大利亚", "澳洲", "荷兰", "俄罗斯", "印度", "泰国", "越南",
	"马来西亚", "菲律宾", "土耳其", "巴西", "阿根廷", "墨西哥", "南非", "埃及",
	"以色列", "阿联酋", "迪拜", "瑞士", "瑞典", "挪威", "丹麦", "芬兰", "意大利",
	"西班牙", "葡萄牙", "比利时", "奥地利", "捷克", "波兰", "乌克兰", "罗马尼亚",
	"希腊", "爱尔兰", "新西兰", "智利", "哥伦比亚", "印尼", "印度尼西亚", "巴基斯坦",
	"孟加拉", "斯里兰卡", "哈萨克斯坦", "蒙古", "柬埔寨", "老挝", "缅甸", "尼泊尔",
	"卡塔尔", "沙特", "伊朗", "伊拉克", "科威特", "巴林", "阿曼", "约旦", "黎巴嫩",
	"塞浦路斯", "冰岛", "卢森堡", "匈牙利", "保加利亚", "塞尔维亚", "克罗地亚",
	"斯洛文尼亚", "斯洛伐克", "爱沙尼亚", "拉脱维亚", "立陶宛", "白俄罗斯",
	"hong kong", "hongkong", "macau", "macao", "taiwan", "singapore", "korea",
	"united kingdom", "germany", "france", "canada", "australia", "netherlands",
	"russia", "india", "thailand", "vietnam", "malaysia", "philippines", "turkey",
	"brazil", "argentina", "mexico", "south africa", "egypt", "israel", "uae",
	"dubai", "switzerland", "sweden", "norway", "denmark", "finland", "italy",
	"spain", "portugal", "belgium", "austria", "czech", "poland", "ukraine",
	"romania", "greece", "ireland", "new zealand", "chile", "colombia", "indonesia",
	"pakistan", "bangladesh", "sri lanka", "kazakhstan", "mongolia", "cambodia",
	"laos", "myanmar", "nepal", "qatar", "saudi", "iran", "iraq", "kuwait",
	"bahrain", "oman", "jordan", "lebanon", "cyprus", "iceland", "luxembourg",
	"hungary", "bulgaria", "serbia", "croatia", "slovenia", "slovakia", "estonia",
	"latvia", "lithuania", "belarus", "moldova", "georgia", "armenia", "azerbaijan",
	"uzbekistan", "kyrgyzstan", "tajikistan", "turkmenistan", "afghanistan",
	"syria", "yemen", "sudan", "ethiopia", "kenya", "tanzania", "nigeria", "ghana",
	"morocco", "algeria", "tunisia", "libya", "angola", "zambia", "zimbabwe",
	"mozambique", "madagascar", "mauritius", "peru", "venezuela", "ecuador",
	"bolivia", "paraguay", "uruguay", "cuba", "panama", "costa rica", "guatemala",
	"honduras", "el salvador", "nicaragua", "dominican", "haiti", "jamaica",
	"puerto rico",
}

// hasFlagEmoji 判断名称里是否包含任意国家/地区旗帜（两个相邻的区域指示符字符）。
func hasFlagEmoji(s string) bool {
	runes := []rune(s)
	for i := 0; i+1 < len(runes); i++ {
		if runes[i] >= 0x1F1E6 && runes[i] <= 0x1F1FF &&
			runes[i+1] >= 0x1F1E6 && runes[i+1] <= 0x1F1FF {
			return true
		}
	}
	return false
}

func containsKeyword(name, lower string, keywords []string) bool {
	for _, kw := range keywords {
		if strings.Contains(name, kw) || strings.Contains(lower, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

// countryHintFromName 从节点名称推断国家：返回 us / jp / other / ""（无法判断）。
func countryHintFromName(name string) string {
	if name == "" {
		return ""
	}
	lower := strings.ToLower(name)
	if usCountryRe.MatchString(lower) || containsKeyword(name, lower, usKeywords) {
		return CountryUS
	}
	if jpCountryRe.MatchString(lower) || containsKeyword(name, lower, jpKeywords) {
		return CountryJP
	}
	if hasFlagEmoji(name) {
		return "other"
	}
	if containsKeyword(name, lower, otherCountryKeywords) {
		return "other"
	}
	return ""
}

// matchCountry 只看节点名称判断是否属于目标国家（保留给纯名称判断与测试使用）。
func matchCountry(link, country string) bool {
	country = normalizeCountry(country)
	if country == CountryAll {
		return true
	}
	return countryHintFromName(nodeName(link)) == country
}

// ---------- 本地 GeoIP（geoip.dat）查询 ----------

type ipRange struct {
	from netip.Addr
	to   netip.Addr
}

type ipRanges struct {
	v4 []ipRange
	v6 []ipRange
}

func (r *ipRanges) add(p netip.Prefix) {
	if !p.IsValid() {
		return
	}
	rng := netipx.RangeOfPrefix(p.Masked())
	ir := ipRange{from: rng.From(), to: rng.To()}
	if p.Addr().Is4() {
		r.v4 = append(r.v4, ir)
	} else {
		r.v6 = append(r.v6, ir)
	}
}

func mergeRanges(list []ipRange) []ipRange {
	if len(list) == 0 {
		return list
	}
	sort.Slice(list, func(i, j int) bool { return list[i].from.Less(list[j].from) })
	out := make([]ipRange, 0, len(list))
	for _, r := range list {
		if len(out) == 0 || out[len(out)-1].to.Less(r.from) {
			out = append(out, r)
			continue
		}
		if out[len(out)-1].to.Less(r.to) {
			out[len(out)-1].to = r.to
		}
	}
	return out
}

func (r *ipRanges) contains(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	list := r.v6
	if addr.Is4() {
		list = r.v4
	} else if !addr.Is6() {
		return false
	}
	idx := sort.Search(len(list), func(i int) bool { return addr.Less(list[i].from) }) - 1
	return idx >= 0 && !list[idx].to.Less(addr)
}

// loadGeoIP 只解析 geoip.dat 中美国（us）和日本（jp）两个条目，构建可二分查询的 IP 区间。
func loadGeoIP(path string) (map[string]*ipRanges, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var list geodata.GeoIPList
	if err := proto.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	out := map[string]*ipRanges{CountryUS: {}, CountryJP: {}}
	for _, entry := range list.Entry {
		code := strings.ToLower(strings.TrimSpace(entry.Code))
		ranges := out[code]
		if ranges == nil || entry.ReverseMatch {
			continue
		}
		for _, cidr := range entry.Cidr {
			if cidr == nil {
				continue
			}
			addr, ok := netip.AddrFromSlice(cidr.Ip)
			if !ok {
				continue
			}
			addr = addr.Unmap()
			bits := int(cidr.Prefix)
			if bits < 0 || bits > addr.BitLen() {
				continue
			}
			ranges.add(netip.PrefixFrom(addr, bits))
		}
	}
	for _, ranges := range out {
		ranges.v4 = mergeRanges(ranges.v4)
		ranges.v6 = mergeRanges(ranges.v6)
	}
	return out, nil
}

// linkHost 取节点服务器主机名（可能是域名或 IP 字面量）。
func linkHost(link string) string {
	if h, _, ok := extractAddrPort(link); ok {
		return strings.Trim(h, "[]")
	}
	if u, err := url.Parse(link); err == nil {
		return strings.Trim(u.Hostname(), "[]")
	}
	return ""
}

// countryMatcher 把节点名称、DNS 解析与本地 geoip.dat 查询组合在一起。
type countryMatcher struct {
	geoPath string
	geoOnce sync.Once
	ranges  map[string]*ipRanges

	hostMu  sync.Mutex
	hostIPs map[string][]netip.Addr

	lookupIP   func(ctx context.Context, host string) ([]netip.Addr, error)
	dnsTimeout time.Duration
}

func newCountryMatcher(geoPath string) *countryMatcher {
	return &countryMatcher{
		geoPath:    geoPath,
		hostIPs:    map[string][]netip.Addr{},
		dnsTimeout: 1200 * time.Millisecond,
		lookupIP: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
	}
}

func (m *countryMatcher) ensureGeo() {
	m.geoOnce.Do(func() {
		if loaded, err := loadGeoIP(m.geoPath); err == nil {
			m.ranges = loaded
		}
	})
}

func (m *countryMatcher) ipInCountry(ip netip.Addr, country string) bool {
	m.ensureGeo()
	ranges := m.ranges[country]
	if ranges == nil {
		return false
	}
	return ranges.contains(ip)
}

func (m *countryMatcher) resolveHost(host string) []netip.Addr {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" {
		return nil
	}
	m.hostMu.Lock()
	if ips, ok := m.hostIPs[host]; ok {
		m.hostMu.Unlock()
		return ips
	}
	m.hostMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), m.dnsTimeout)
	defer cancel()
	ips, err := m.lookupIP(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil
	}
	for i := range ips {
		ips[i] = ips[i].Unmap()
	}
	m.hostMu.Lock()
	m.hostIPs[host] = ips
	m.hostMu.Unlock()
	return ips
}

func (m *countryMatcher) matchLinkIP(link, country string) bool {
	host := linkHost(link)
	if host == "" {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return m.ipInCountry(ip, country)
	}
	for _, ip := range m.resolveHost(host) {
		if m.ipInCountry(ip, country) {
			return true
		}
	}
	return false
}

// MatchLink 判断单个节点是否属于目标国家。
func (m *countryMatcher) MatchLink(link, country string) bool {
	country = normalizeCountry(country)
	if country == CountryAll {
		return true
	}
	switch hint := countryHintFromName(nodeName(link)); hint {
	case country:
		return true
	case "":
		return m.matchLinkIP(link, country)
	default:
		return false // 名称已明确标注为其它国家/地区
	}
}

// FilterLinks 批量过滤节点：先看名称，名称无法判断时并发解析域名 / 查询本地 GeoIP。
// 返回保留的节点和移除数量；country 为 all 时原样返回。
func (m *countryMatcher) FilterLinks(links []string, country string) ([]string, int) {
	country = normalizeCountry(country)
	if country == CountryAll {
		return links, 0
	}
	keep := make([]bool, len(links))
	var needIP []int
	for i, link := range links {
		switch hint := countryHintFromName(nodeName(link)); hint {
		case country:
			keep[i] = true
		case "":
			needIP = append(needIP, i)
		}
	}
	if len(needIP) > 0 {
		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup
		for _, idx := range needIP {
			idx := idx
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if m.matchLinkIP(links[idx], country) {
					keep[idx] = true
				}
			}()
		}
		wg.Wait()
	}
	out := make([]string, 0, len(links))
	removed := 0
	for i, link := range links {
		if keep[i] {
			out = append(out, link)
		} else {
			removed++
		}
	}
	return out, removed
}
