package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestEnvAPIValidation 验证 /api/env 对非法方法与非法操作的拒绝，
// 不触碰真实的用户环境变量。
func TestEnvAPIValidation(t *testing.T) {
	s := &Service{}
	srv := httptest.NewServer(s.newMux())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/env")
	if err != nil {
		t.Fatal(err)
	}
	var getResp struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
		Env   *proxyEnvSnapshot `json:"env"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	// Windows 上应能读到快照；其它平台返回明确的不支持提示。
	if !getResp.OK && getResp.Error == "" {
		t.Fatal("GET /api/env 失败时应给出错误说明")
	}
	if getResp.OK && getResp.Env == nil {
		t.Fatal("GET /api/env 成功时应返回 env 快照")
	}

	cases := []struct {
		name string
		body string
	}{
		{"未知操作", `{"action":"unknown"}`},
		{"非法 JSON", `{`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := http.Post(srv.URL+"/api/env", "application/json", strings.NewReader(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			var r struct {
				OK    bool   `json:"ok"`
				Error string `json:"error"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
				t.Fatal(err)
			}
			if r.OK || r.Error == "" {
				t.Fatalf("应返回 ok:false 与错误说明，got %+v", r)
			}
		})
	}
}
