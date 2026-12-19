package app

// 运行报告：收集一次执行的全过程信息（订阅、节点、TCP、xray 实测、最终选择）。
// 不再生成 HTML 文件；保存时转换成 JSON 友好的 reportView 写入 SQLite，
// 桌面窗口的「选点报告」页面读取数据库后直接渲染。

import (
	"fmt"
	"math"
	"net"
	"time"
)

type reportSub struct {
	url   string
	ok    bool
	count int
	err   string
}

type reportNode struct {
	link       string
	name       string
	addr       string
	tcpOK      bool
	tcpText    string
	tcpErr     string
	xrayTested bool
	latencyMs  float64 // xrayTested 且验证失败时为 +Inf
	packetLoss float64 // 探测丢包率 0~1
	speedBps   float64
	speedText  string
	errText    string
	candidate  bool // 进入下载实测的前 top 名
	winner     bool
}

type reportData struct {
	Started      time.Time
	proto        string
	subs         []reportSub
	fetchFailed  int
	totalRaw     int
	deduped      int
	unparsed     int
	tcpPassed    int
	nodes        []*reportNode
	winner       string
	finished     time.Time
	ok           bool
	errText      string
	latencyURL   string
	maxLatencyMs int
	country      string
}

var RunReport reportData

func (r *reportData) addSub(u string, count int, errMsg string) {
	r.subs = append(r.subs, reportSub{url: u, ok: errMsg == "", count: count, err: errMsg})
}

func (r *reportData) setFetch(proto string, totalRaw, deduped, unparsed, fetchFailed int) {
	r.proto, r.totalRaw, r.deduped, r.unparsed, r.fetchFailed = proto, totalRaw, deduped, unparsed, fetchFailed
}

// setNodes 依据 TCP 连通测试结果建立节点明细（顺序与去重后的节点一致；
// stats 为 nil 表示跳过了 TCP 测试，全部视为通过）。
func (r *reportData) setNodes(links []string, stats []tcpStat) {
	r.nodes = make([]*reportNode, 0, len(links))
	for i, link := range links {
		n := &reportNode{link: link, name: nodeName(link), tcpOK: true, tcpText: "未测试", latencyMs: math.Inf(1)}
		if h, p, ok := extractAddrPort(link); ok {
			n.addr = net.JoinHostPort(h, p)
		}
		if i < len(stats) {
			s := stats[i]
			n.tcpOK = s.ok
			if s.ok {
				n.tcpText = fmt.Sprintf("%.0fms", s.cost.Seconds()*1000)
			} else {
				n.tcpText = "失败"
				if s.err != nil {
					n.tcpErr = s.err.Error()
				}
			}
		}
		r.nodes = append(r.nodes, n)
	}
	r.tcpPassed = 0
	for _, n := range r.nodes {
		if n.tcpOK {
			r.tcpPassed++
		}
	}
}

// setXray 把 xray 实测结果合并进节点明细（candidate 标记随行携带）。
func (r *reportData) setXray(rows []nodeResult) {
	byLink := make(map[string]*reportNode, len(r.nodes))
	for _, n := range r.nodes {
		byLink[n.link] = n
	}
	for _, row := range rows {
		n, ok := byLink[row.link]
		if !ok {
			continue
		}
		n.xrayTested = true
		n.latencyMs = row.latencyMs
		n.packetLoss = row.packetLoss
		n.speedBps = row.speedBps
		n.speedText = row.speedText
		n.errText = row.errText
		n.candidate = row.candidate
	}
}

// setNodeError 记录某个节点在进入 xray 实测前就失败的原始原因（例如测试实例创建失败）。
func (r *reportData) setNodeError(link, msg string) {
	for _, n := range r.nodes {
		if n.link == link {
			n.errText = msg
			return
		}
	}
}

func (r *reportData) setWinner(link string) {
	r.winner = link
	for _, n := range r.nodes {
		n.winner = n.link == link
	}
}

// ---------- 对外展示用的 JSON 结构（写入 SQLite 的 data 字段） ----------

type reportSubView struct {
	URL   string `json:"url"`
	OK    bool   `json:"ok"`
	Count int    `json:"count"`
	Err   string `json:"err"`
}

type reportNodeView struct {
	Name       string  `json:"name"`
	Addr       string  `json:"addr"`
	TCPOK      bool    `json:"tcpOk"`
	TCPText    string  `json:"tcpText"`
	TCPErr     string  `json:"tcpErr"`
	XrayTested bool    `json:"xrayTested"`
	LatencyOK  bool    `json:"latencyOk"`
	LatencyMs  float64 `json:"latencyMs"` // LatencyOK 为 true 时有效，否则为 0
	PacketLoss float64 `json:"packetLoss"`
	SpeedBps   float64 `json:"speedBps"`
	SpeedText  string  `json:"speedText"`
	ErrText    string  `json:"errText"`
	Candidate  bool    `json:"candidate"`
	Winner     bool    `json:"winner"`
}

type reportView struct {
	ID           int64            `json:"id"`
	Started      time.Time        `json:"started"`
	Finished     time.Time        `json:"finished"`
	DurationSec  float64          `json:"durationSec"`
	Proto        string           `json:"proto"`
	OK           bool             `json:"ok"`
	Error        string           `json:"error"`
	Winner       string           `json:"winner"`
	SubsOK       int              `json:"subsOk"`
	SubsTotal    int              `json:"subsTotal"`
	FetchFailed  int              `json:"fetchFailed"`
	TotalRaw     int              `json:"totalRaw"`
	Deduped      int              `json:"deduped"`
	Unparsed     int              `json:"unparsed"`
	TCPPassed    int              `json:"tcpPassed"`
	Verified     int              `json:"verified"`
	LatencyURL   string           `json:"latencyURL"`
	MaxLatencyMs int              `json:"maxLatencyMs"`
	Country      string           `json:"country"`
	Subs         []reportSubView  `json:"subs"`
	Nodes        []reportNodeView `json:"nodes"`
}

// view 把内部报告数据转换为可 JSON 序列化的结构，供 SQLite 与前端使用。
func (r *reportData) view() reportView {
	fin := r.finished
	if fin.IsZero() {
		fin = time.Now()
	}
	dur := 0.0
	if !r.Started.IsZero() {
		dur = fin.Sub(r.Started).Seconds()
		if dur < 0 {
			dur = 0
		}
	}
	v := reportView{
		Started:      r.Started,
		Finished:     fin,
		DurationSec:  dur,
		Proto:        r.proto,
		OK:           r.ok,
		Error:        r.errText,
		FetchFailed:  r.fetchFailed,
		TotalRaw:     r.totalRaw,
		Deduped:      r.deduped,
		Unparsed:     r.unparsed,
		TCPPassed:    r.tcpPassed,
		LatencyURL:   r.latencyURL,
		MaxLatencyMs: r.maxLatencyMs,
		Country:      normalizeCountry(r.country),
		Subs:         make([]reportSubView, 0, len(r.subs)),
		Nodes:        make([]reportNodeView, 0, len(r.nodes)),
	}
	for _, s := range r.subs {
		if s.ok {
			v.SubsOK++
		}
		v.Subs = append(v.Subs, reportSubView{URL: s.url, OK: s.ok, Count: s.count, Err: s.err})
	}
	v.SubsTotal = len(r.subs)
	for _, n := range r.nodes {
		latOK := n.xrayTested && !math.IsInf(n.latencyMs, 1) && !math.IsNaN(n.latencyMs) && n.latencyMs > 0
		if latOK {
			v.Verified++
		}
		nv := reportNodeView{
			Name:       n.name,
			Addr:       n.addr,
			TCPOK:      n.tcpOK,
			TCPText:    n.tcpText,
			TCPErr:     n.tcpErr,
			XrayTested: n.xrayTested,
			LatencyOK:  latOK,
			PacketLoss: n.packetLoss,
			SpeedBps:   n.speedBps,
			SpeedText:  n.speedText,
			ErrText:    n.errText,
			Candidate:  n.candidate,
			Winner:     n.winner,
		}
		if latOK {
			nv.LatencyMs = n.latencyMs
		}
		if n.winner {
			if n.name != "" {
				v.Winner = n.name
			} else {
				v.Winner = n.addr
			}
		}
		v.Nodes = append(v.Nodes, nv)
	}
	if v.Winner == "" && r.winner != "" {
		v.Winner = nodeName(r.winner)
	}
	return v
}
