//go:build windows

package app

// Windows 专属测试：直接验证 /api/env 的添加与删除能真正改到当前用户环境变量。
// 测试结束后会把用户原有的 HTTP_PROXY / HTTPS_PROXY 原样恢复。

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// restoreUserProxyEnv 用 base64 传值，避免任意原值里的引号/换行破坏 PowerShell 命令。
func restoreUserProxyEnv(httpVal, httpsVal string) error {
	b, err := json.Marshal(map[string]string{"HTTP_PROXY": httpVal, "HTTPS_PROXY": httpsVal})
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(b)
	command := fmt.Sprintf(
		`$d=[Convert]::FromBase64String('%s'); $j=[Text.Encoding]::UTF8.GetString($d) | ConvertFrom-Json; foreach($n in 'HTTP_PROXY','HTTPS_PROXY'){ $v=$j.$n; if($null -eq $v -or $v -eq ''){ [Environment]::SetEnvironmentVariable($n,$null,'User') } else { [Environment]::SetEnvironmentVariable($n,$v,'User') } }`,
		encoded,
	)
	_, err = runUserEnvPowerShell(command)
	return err
}

func postEnvAction(t *testing.T, baseURL, action string) (bool, string, *proxyEnvSnapshot) {
	t.Helper()
	resp, err := http.Post(baseURL+"/api/env", "application/json", strings.NewReader(`{"action":"`+action+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r struct {
		OK      bool              `json:"ok"`
		Error   string            `json:"error"`
		Message string            `json:"message"`
		Env     *proxyEnvSnapshot `json:"env"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatal(err)
	}
	return r.OK, r.Error, r.Env
}

func TestProxyEnvAddDeleteAPI(t *testing.T) {
	origHTTP, origHTTPS, err := readUserProxyEnv()
	if err != nil {
		t.Skipf("当前环境无法调用 PowerShell: %v", err)
	}
	defer func() {
		if err := restoreUserProxyEnv(origHTTP, origHTTPS); err != nil {
			t.Errorf("恢复原用户环境变量失败: %v", err)
		}
	}()

	srv := httptest.NewServer((&Service{}).newMux())
	defer srv.Close()

	ok, msg, snap := postEnvAction(t, srv.URL, "add")
	if !ok {
		t.Fatalf("添加环境变量失败: %s", msg)
	}
	if snap == nil || snap.HTTPProxy != DefaultProxyEnvValue || snap.HTTPSProxy != DefaultProxyEnvValue || !snap.Configured {
		t.Fatalf("添加后快照不符: %+v", snap)
	}

	ok, msg, snap = postEnvAction(t, srv.URL, "delete")
	if !ok {
		t.Fatalf("删除环境变量失败: %s", msg)
	}
	if snap == nil || snap.HTTPProxy != "" || snap.HTTPSProxy != "" || snap.Configured {
		t.Fatalf("删除后快照不符: %+v", snap)
	}
}
