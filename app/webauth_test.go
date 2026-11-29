package app

// Web 控制台鉴权的单元测试。
//
// 这块逻辑直接决定"控制台能不能被外人看到"，所以覆盖得比较细：
// 令牌从哪来、缺令牌时各端点怎么响应、对外监听时会不会漏配令牌。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// isLoopbackHost 的判定：错判方向会把控制台意外暴露出去，所以边界都测到。
func TestIsLoopbackHost(t *testing.T) {
	cases := []struct {
		host string
		want bool
	}{
		{"127.0.0.1", true},
		{"127.0.0.5", true},
		{"::1", true},
		{"[::1]", true},
		{"localhost", true},
		{"LocalHost", true},
		{"", true}, // 没配 = 默认本机模式
		{"0.0.0.0", false},
		{"::", false},
		{"192.168.1.10", false},
		{"example.com", false}, // 主机名一律当成对外开放
	}
	for _, c := range cases {
		if got := isLoopbackHost(c.host); got != c.want {
			t.Errorf("isLoopbackHost(%q) = %v，应为 %v", c.host, got, c.want)
		}
	}
}

// 对外监听却没有令牌时必须自动补一个：不能让人以为"开了但没锁"。
func TestApplyWebOverridesAutoToken(t *testing.T) {
	t.Run("对外监听且无令牌 → 自动生成", func(t *testing.T) {
		cfg := appConfig{WebListen: "0.0.0.0"}
		applyWebOverrides(&cfg, func(string) string { return "" })
		if cfg.WebToken == "" {
			t.Fatal("对外监听却没生成访问令牌，控制台会裸奔")
		}
		if len(cfg.WebToken) < 32 {
			t.Errorf("自动生成的令牌只有 %d 位，太短了", len(cfg.WebToken))
		}
	})

	t.Run("本机监听 → 不生成令牌", func(t *testing.T) {
		cfg := appConfig{WebListen: "127.0.0.1"}
		applyWebOverrides(&cfg, func(string) string { return "" })
		if cfg.WebToken != "" {
			t.Errorf("本机监听不该生成令牌，实际 %q", cfg.WebToken)
		}
	})

	t.Run("环境变量覆盖监听地址与令牌", func(t *testing.T) {
		cfg := appConfig{WebListen: "127.0.0.1", WebToken: "from-file"}
		applyWebOverrides(&cfg, func(k string) string {
			switch k {
			case envWebListen:
				return "0.0.0.0"
			case envWebToken:
				return "from-env"
			}
			return ""
		})
		if cfg.WebListen != "0.0.0.0" || cfg.WebToken != "from-env" {
			t.Errorf("环境变量未生效: listen=%q token=%q", cfg.WebListen, cfg.WebToken)
		}
	})

	t.Run("环境变量只给监听地址时，令牌仍会自动生成", func(t *testing.T) {
		cfg := appConfig{}
		applyWebOverrides(&cfg, func(k string) string {
			if k == envWebListen {
				return "0.0.0.0"
			}
			return ""
		})
		if cfg.WebToken == "" {
			t.Fatal("环境变量开了对外监听但没有令牌")
		}
	})
}

// 中间件：令牌从 Cookie / URL 参数 / 请求头三个口子都能进。
func TestRequireToken(t *testing.T) {
	const token = "s3cret-token"
	hit := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		w.WriteHeader(http.StatusOK)
	})
	h := requireToken(token, next)

	reset := func() { hit = false }

	t.Run("无令牌访问页面 → 跳登录页", func(t *testing.T) {
		reset()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if hit {
			t.Fatal("无令牌不该放行")
		}
		if rec.Code != http.StatusFound {
			t.Fatalf("状态码 %d，应为 302", rec.Code)
		}
		loc := rec.Header().Get("Location")
		if !strings.HasPrefix(loc, "/login?next=") {
			t.Errorf("Location = %q，应带上原地址以便登录后跳回", loc)
		}
	})

	t.Run("无令牌访问 API → 401 JSON", func(t *testing.T) {
		reset()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
		if hit {
			t.Fatal("无令牌不该放行")
		}
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("状态码 %d，应为 401", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("Content-Type = %q，应为 JSON", ct)
		}
	})

	t.Run("错误令牌 → 不放行", func(t *testing.T) {
		reset()
		req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
		req.Header.Set(tokenHeader, "wrong")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if hit {
			t.Fatal("错误令牌不该放行")
		}
	})

	t.Run("Cookie 带正确令牌 → 放行", func(t *testing.T) {
		reset()
		req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
		req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if !hit {
			t.Fatal("带正确 Cookie 的请求应放行")
		}
	})

	t.Run("请求头带正确令牌 → 放行", func(t *testing.T) {
		reset()
		req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
		req.Header.Set(tokenHeader, token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if !hit {
			t.Fatal("带正确请求头的请求应放行")
		}
	})

	t.Run("URL 参数带令牌且是页面请求 → 种 Cookie 并跳干净地址", func(t *testing.T) {
		reset()
		req := httptest.NewRequest(http.MethodGet, "/?token="+token, nil)
		req.Header.Set("Accept", "text/html")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if hit {
			t.Fatal("带 ?token= 的页面请求应先重定向，不该直接放行")
		}
		if rec.Code != http.StatusFound {
			t.Fatalf("状态码 %d，应为 302", rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "/" {
			t.Errorf("Location = %q，应为去掉 token 后的 /", loc)
		}
		if len(rec.Result().Cookies()) == 0 {
			t.Error("重定向时应当种下登录 Cookie")
		}
	})

	t.Run("URL 参数带令牌但不是页面请求（PAC）→ 直接放行", func(t *testing.T) {
		reset()
		req := httptest.NewRequest(http.MethodGet, "/pac?token="+token, nil)
		req.Header.Set("Accept", "*/*")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if !hit {
			t.Fatal("PAC 请求带令牌应直接放行，重定向会让浏览器取不到 PAC 脚本")
		}
	})

	t.Run("登录页本身不需要令牌", func(t *testing.T) {
		reset()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/login", nil))
		if !hit {
			t.Fatal("登录页不该被令牌拦住，否则永远登不进去")
		}
	})

	t.Run("令牌为空表示未启用鉴权 → 全放行", func(t *testing.T) {
		reset()
		open := requireToken("", next)
		rec := httptest.NewRecorder()
		open.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
		if !hit {
			t.Fatal("没启用鉴权时不该拦请求")
		}
	})
}

// 登录流程：表单、正确令牌、错误令牌。
func TestHandleLogin(t *testing.T) {
	s := &Service{cfg: appConfig{WebToken: "login-token"}}

	t.Run("GET 出登录表单", func(t *testing.T) {
		rec := httptest.NewRecorder()
		s.handleLogin(rec, httptest.NewRequest(http.MethodGet, "/login", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("状态码 %d，应为 200", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "访问令牌") {
			t.Error("登录页里应能看到令牌输入框")
		}
	})

	t.Run("POST 正确令牌 → 写 Cookie 并跳转", func(t *testing.T) {
		form := strings.NewReader("token=login-token&next=/")
		req := httptest.NewRequest(http.MethodPost, "/login", form)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		s.handleLogin(rec, req)
		if rec.Code != http.StatusFound {
			t.Fatalf("状态码 %d，应为 302", rec.Code)
		}
		cookies := rec.Result().Cookies()
		if len(cookies) == 0 || cookies[0].Value != "login-token" {
			t.Fatal("登录成功后应当种下带令牌的 Cookie")
		}
		if !cookies[0].HttpOnly {
			t.Error("登录 Cookie 应当是 HttpOnly，避免被 JS 读走")
		}
	})

	t.Run("POST 错误令牌 → 401 且不给 Cookie", func(t *testing.T) {
		form := strings.NewReader("token=nope")
		req := httptest.NewRequest(http.MethodPost, "/login", form)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		s.handleLogin(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("状态码 %d，应为 401", rec.Code)
		}
		if len(rec.Result().Cookies()) != 0 {
			t.Error("令牌不对时不该种 Cookie")
		}
	})

	t.Run("next 只允许站内相对路径", func(t *testing.T) {
		form := strings.NewReader("token=login-token&next=https://evil.example.com/")
		req := httptest.NewRequest(http.MethodPost, "/login", form)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		s.handleLogin(rec, req)
		if loc := rec.Header().Get("Location"); loc != "/" {
			t.Errorf("Location = %q，应被挡回 /（开放重定向）", loc)
		}
	})
}

// PAC 地址必须带上令牌：浏览器取 PAC 不带 Cookie，没令牌就取不到。
func TestPacQuery(t *testing.T) {
	q := pacQuery("tok")
	if !strings.Contains(q, "token=tok") {
		t.Errorf("PAC 查询串 %q 应包含 token", q)
	}
	if !strings.Contains(q, "t=") {
		t.Errorf("PAC 查询串 %q 应包含随机参数", q)
	}
	if strings.Contains(pacQuery(""), "token=") {
		t.Error("没有令牌时不该带 token 参数")
	}
}

// 令牌比较必须是常数时间，且空令牌不能被当成"匹配"。
func TestTokenOK(t *testing.T) {
	if !tokenOK("abc", "abc") {
		t.Error("相同令牌应匹配")
	}
	if tokenOK("abc", "abd") {
		t.Error("不同令牌不应匹配")
	}
	if tokenOK("", "") {
		t.Error("空令牌不应被当成匹配")
	}
	if tokenOK("abc", "") {
		t.Error("空输入不应匹配")
	}
}
