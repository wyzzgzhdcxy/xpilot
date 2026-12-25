package app

// 当前用户的 HTTP_PROXY / HTTPS_PROXY 环境变量配置。
// 行为参考桌面上的「添加HTTP代理环境变量.bat」与「删除HTTP代理环境变量.bat」：
//   - 添加：把两个变量都设为 http://127.0.0.1:10808（User 作用域，逐项回读校验）
//   - 删除：把两个变量从 User 作用域删掉（逐项回读校验）
//   - 只改当前用户，不动系统变量，也不影响已运行的程序；重新打开应用后生效。

import (
	"encoding/json"
	"net/http"
)

// DefaultProxyEnvValue 是「添加环境变量」写入的代理地址，与 xray 主端口及 bat 脚本一致。
const DefaultProxyEnvValue = "http://127.0.0.1:10808"

// proxyEnvSnapshot 是环境变量配置页展示的当前状态。
type proxyEnvSnapshot struct {
	HTTPProxy  string `json:"httpProxy"`
	HTTPSProxy string `json:"httpsProxy"`
	Target     string `json:"target"`
	Configured bool   `json:"configured"`
}

func proxyEnvSnapshotNow() (proxyEnvSnapshot, error) {
	httpProxy, httpsProxy, err := readUserProxyEnv()
	if err != nil {
		return proxyEnvSnapshot{}, err
	}
	return proxyEnvSnapshot{
		HTTPProxy:  httpProxy,
		HTTPSProxy: httpsProxy,
		Target:     DefaultProxyEnvValue,
		Configured: httpProxy == DefaultProxyEnvValue && httpsProxy == DefaultProxyEnvValue,
	}, nil
}

// handleEnv：GET 返回当前用户代理环境变量快照；POST 根据 action 添加或删除。
func (s *Service) handleEnv(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		snap, err := proxyEnvSnapshotNow()
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "env": snap})
	case http.MethodPost:
		var req struct {
			Action string `json:"action"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": "请求格式错误"})
			return
		}
		var msg string
		switch req.Action {
		case "add":
			if err := setUserProxyEnv(DefaultProxyEnvValue); err != nil {
				writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			msg = "已将 HTTP_PROXY 和 HTTPS_PROXY 设为 " + DefaultProxyEnvValue
		case "delete":
			if err := deleteUserProxyEnv(); err != nil {
				writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			msg = "已删除当前用户的 HTTP_PROXY 和 HTTPS_PROXY"
		default:
			writeJSON(w, map[string]any{"ok": false, "error": "未知操作：" + req.Action})
			return
		}
		snap, err := proxyEnvSnapshotNow()
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": msg + "，但回读状态失败：" + err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "env": snap, "message": msg})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
