package app

// Web 控制台的访问鉴权。
//
// 控制台默认只监听 127.0.0.1，靠绑定地址挡住外部访问 —— 这是本机使用时最省事、
// 也最安全的形态。但部署到服务器上、需要从外网浏览器打开控制台配参数时，
// 就得把监听地址改成 0.0.0.0；这时控制台上的接口（订阅地址、节点链接、开关、
// 访问日志）全都是公开的，所以必须配一个访问令牌，本文件就是这套鉴权的实现。
//
// 令牌从三个地方取，优先级从高到低：
//  1. Cookie xpilot_token —— 登录页登录成功后写入
//  2. URL 参数 ?token=xxx  —— 方便"复制一条带令牌的链接直接打开"
//  3. 请求头 X-Access-Token —— 给脚本 / 命令行用
//
// 用 ?token= 打开页面时会立刻种下 Cookie 并重定向到不带参数的干净 URL，
// 避免令牌长期留在浏览器历史和地址栏里。
//
// PAC 地址也走这套鉴权（浏览器取 PAC 时不会带 Cookie，只能靠 URL 参数带令牌），
// 所以写进系统代理的 PAC 地址自带 token 参数，见 pacQuery。

import (
	"crypto/subtle"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

const (
	// authCookieName 是登录成功后写入的 Cookie 名。
	authCookieName = "xpilot_token"
	// tokenHeader 是给脚本用的请求头名。
	tokenHeader = "X-Access-Token"
	// envWebListen / envWebToken 是部署时用的环境变量名。
	// 优先级高于网页上的设置：两者同时存在时以环境变量为准。
	envWebListen = "XPILOT_WEB_LISTEN"
	envWebToken  = "XPILOT_WEB_TOKEN"
)

// requestToken 从请求里取访问令牌：Cookie > URL 参数 > 请求头。
func requestToken(r *http.Request) string {
	if c, err := r.Cookie(authCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	if v := r.URL.Query().Get("token"); v != "" {
		return v
	}
	return r.Header.Get(tokenHeader)
}

// tokenOK 常数时间比较令牌：不靠响应时间差去猜令牌。
func tokenOK(want, got string) bool {
	if want == "" || got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}

// hasAuthCookie 判断请求里是否已经带了登录 Cookie。
func hasAuthCookie(r *http.Request) bool {
	c, err := r.Cookie(authCookieName)
	return err == nil && c.Value != ""
}

// setAuthCookie 写登录 Cookie。
func setAuthCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true, // 不给 JS 读：即使页面里出了 XSS，也偷不走这个令牌
		SameSite: http.SameSiteLaxMode,
		MaxAge:   30 * 24 * 3600,
	})
}

// wantsHTML 判断请求是不是要一个 HTML 页面。
// 只有页面请求才做"种 Cookie + 重定向"那套；PAC、图标、API 这些子资源
// 必须直接拿到内容，重定向会让浏览器或 PAC 客户端拿不到。
func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// cleanPath 返回去掉 token 参数后的干净路径（保留其它查询参数）。
func cleanPath(r *http.Request) string {
	q := r.URL.Query()
	q.Del("token")
	u := *r.URL
	u.RawQuery = q.Encode()
	return u.RequestURI()
}

// requireToken 是令牌校验中间件：没带正确令牌的一律不放行。
// token 为空表示没启用鉴权，直接放行。
func requireToken(token string, next http.Handler) http.Handler {
	if token == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 登录页本身不需要令牌 —— 否则永远登不进去
		if r.URL.Path == "/login" {
			next.ServeHTTP(w, r)
			return
		}
		if tokenOK(token, requestToken(r)) {
			// 从 ?token= 进来的：种下 Cookie 后跳到干净 URL，
			// 令牌就不会一直留在地址栏和浏览器历史里。
			if r.URL.Query().Get("token") != "" && !hasAuthCookie(r) && wantsHTML(r) {
				setAuthCookie(w, token)
				http.Redirect(w, r, cleanPath(r), http.StatusFound)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		// API 请求返回 JSON 错误（页面里的 JS 才能正确处理），
		// 页面请求跳登录页。带上原地址，登录完能回到原来在看的那一页。
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"ok":false,"error":"未授权：缺少或错误的访问令牌"}`)
			return
		}
		// 6001 端口只提供 PAC 文件，不再有登录页可跳转；令牌不对直接拒绝。
		if r.URL.Path == "/pac" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
	})
}

// isLoopbackHost 判断监听地址是不是只在本机可达。
//
//	127.0.0.1 / ::1 / localhost  → 只在本机，外部连不上
//	0.0.0.0 / :: / 具体 IP      → 对外开放
//
// 主机名一律当成"对外开放"：域名可能解析到任意地址，
// 猜错方向的后果（以为锁住了其实没锁）比猜松一点严重得多。
func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(host)
	if h == "" {
		return true // 没配就是默认的本机模式
	}
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(h, "[]"))
	if ip == nil {
		return false
	}
	return ip.IsLoopback()
}

// loginTemplate 是登录页模板。令牌输入框用 password 类型，不回显。
var loginTemplate = template.Must(template.New("login").Parse(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>xpilot 控制台 - 登录</title>
<style>
:root{color-scheme:dark}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;
     background:#0f1115;color:#e6e8eb;
     font:15px/1.6 -apple-system,BlinkMacSystemFont,"Segoe UI","Microsoft YaHei",sans-serif}
.card{width:min(380px,92vw);background:#171a20;border:1px solid #262b34;border-radius:14px;padding:28px 26px}
h1{margin:0 0 4px;font-size:18px;font-weight:600}
p.sub{margin:0 0 20px;color:#8b93a1;font-size:13px}
input[type=password]{width:100%;padding:11px 12px;border-radius:9px;border:1px solid #2f3540;
     background:#0f1217;color:#e6e8eb;font-size:15px;outline:none}
input[type=password]:focus{border-color:#2f7cf6}
button{width:100%;margin-top:14px;padding:11px 12px;border-radius:9px;border:0;
     background:#2f7cf6;color:#fff;font-size:15px;cursor:pointer}
button:hover{background:#4a8df8}
.err{margin:0 0 14px;padding:9px 11px;border-radius:9px;background:#3a1f22;
     border:1px solid #6b2f34;color:#ff9a9f;font-size:13px}
.tip{margin:16px 0 0;color:#6f7784;font-size:12px;line-height:1.6}
code{background:#0f1217;border:1px solid #262b34;border-radius:4px;padding:1px 5px;font-size:11px}
</style>
</head>
<body>
<div class="card">
  <h1>xpilot 控制台</h1>
  <p class="sub">请输入访问令牌登录</p>
  {{if .Error}}<p class="err">{{.Error}}</p>{{end}}
  <form method="post" action="/login">
    <input type="hidden" name="next" value="{{.Next}}">
    <input type="password" name="token" placeholder="访问令牌" autofocus
           autocomplete="current-password" required>
    <button type="submit">登录</button>
  </form>
  <p class="tip">
    令牌在服务器日志里；也可以在数据目录的 <code>config/xpilot.json</code> 里看
    <code>webToken</code> 字段。
  </p>
</div>
</body>
</html>`))

// handleLogin 登录页：GET 出表单，POST 校验令牌并写 Cookie。
func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.renderLogin(w, "", r.URL.Query().Get("next"))
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			s.renderLogin(w, "请求格式错误", "")
			return
		}
		if tokenOK(s.cfg.WebToken, r.FormValue("token")) {
			setAuthCookie(w, s.cfg.WebToken)
			next := r.FormValue("next")
			// 只允许站内相对路径，避免被拿去做开放重定向
			if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
				next = "/"
			}
			http.Redirect(w, r, next, http.StatusFound)
			return
		}
		s.renderLogin(w, "令牌不正确", r.FormValue("next"))
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// renderLogin 渲染登录页。errMsg 非空时返回 401，让浏览器知道这次没登进去。
func (s *Service) renderLogin(w http.ResponseWriter, errMsg, next string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if errMsg != "" {
		w.WriteHeader(http.StatusUnauthorized)
	}
	_ = loginTemplate.Execute(w, map[string]string{"Error": errMsg, "Next": next})
}

// applyWebOverrides 应用环境变量覆盖与"对外监听必须带令牌"这条兜底规则。
// 单独抽出来是为了能单独测。
func applyWebOverrides(cfg *appConfig, getenv func(string) string) {
	if v := strings.TrimSpace(getenv(envWebListen)); v != "" {
		cfg.WebListen = v
	}
	if v := strings.TrimSpace(getenv(envWebToken)); v != "" {
		cfg.WebToken = v
	}
	// 对外监听却没有令牌 = 控制台裸奔。宁可自动生成一个，
	// 也不能让人以为"开了但没锁"。
	if !isLoopbackHost(cfg.WebListen) && cfg.WebToken == "" {
		cfg.WebToken = randHex(32)
		fmt.Println("控制台对外监听但未设置访问令牌，已自动生成一个（见下方日志）")
	}
}

// pacQuery 生成 PAC 地址的查询串。
//
//	token —— 浏览器取 PAC 脚本时不会带 Cookie，只能靠 URL 参数把令牌带上。
//	         写进系统代理的是 127.0.0.1 的本地地址，令牌不会外泄到网络上。
//	随机串 —— URL 变化强制浏览器重新拉取 PAC，手改过的 PAC 规则最迟下一轮生效。
func pacQuery(token string) string {
	q := "t=" + randHex(12)
	if token != "" {
		q = "token=" + url.QueryEscape(token) + "&" + q
	}
	return q
}

// localIPs 列出本机所有非回环 IPv4 地址，用于启动日志提示"该用哪个地址访问"。
// 服务器上有公网 IP、内网 IP、NAT 出口等多个地址，用户常猜错。
func localIPs() []string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []string
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok || ipn.IP.IsLoopback() || ipn.IP.To4() == nil {
			continue
		}
		out = append(out, ipn.IP.String())
	}
	sort.Strings(out)
	return out
}

// webListenAddr 返回控制台实际监听的地址。
func webListenAddr(listen string) string {
	h := strings.TrimSpace(listen)
	if h == "" {
		h = "127.0.0.1"
	}
	return net.JoinHostPort(h, fmt.Sprint(DefaultWebPort))
}
