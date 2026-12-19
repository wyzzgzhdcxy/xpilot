package app

// 当前运行节点的分享链接持久化。
//
// 选点成功后把原始 vless:// 分享链接保存到 config/current-node.txt，
// 状态页用它生成二维码供手机 v2rayNG 扫码导入。
// 老版本升级上来的用户没有这个文件，此时尝试从 config.json 反解出等价的
// vless 分享链接（覆盖 buildXrayConfig 会写入的字段）。

import (
	"encoding/json"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const currentNodeFile = "current-node.txt"

// readCurrentNodeLink 读取当前节点分享链接：优先 current-node.txt，
// 不存在或内容无效时从 config.json 反解；都没有则返回空串。
func readCurrentNodeLink(cfgDir string) string {
	if data, err := os.ReadFile(filepath.Join(cfgDir, currentNodeFile)); err == nil {
		link := strings.TrimSpace(string(data))
		if strings.HasPrefix(strings.ToLower(link), "vless://") {
			return sanitizeNodeLink(link)
		}
	}
	return nodeLinkFromConfig(cfgDir)
}

func writeCurrentNodeLink(cfgDir, link string) error {
	link = sanitizeNodeLink(strings.TrimSpace(link))
	if link == "" {
		return nil
	}
	return os.WriteFile(filepath.Join(cfgDir, currentNodeFile), []byte(link+"\n"), 0o600)
}

// nodeLinkFromConfig 从生成的 xray config.json 中恢复当前 proxy 出站的分享链接。
func nodeLinkFromConfig(cfgDir string) string {
	data, err := os.ReadFile(filepath.Join(cfgDir, "config.json"))
	if err != nil {
		return ""
	}
	var cfg struct {
		Outbounds []struct {
			Tag      string `json:"tag"`
			Protocol string `json:"protocol"`
			Settings struct {
				Vnext []struct {
					Address string `json:"address"`
					Port    int    `json:"port"`
					Users   []struct {
						ID         string `json:"id"`
						Flow       string `json:"flow"`
						Encryption string `json:"encryption"`
					} `json:"users"`
				} `json:"vnext"`
			} `json:"settings"`
			StreamSettings struct {
				Network         string `json:"network"`
				Security        string `json:"security"`
				RealitySettings struct {
					ServerName  string `json:"serverName"`
					PublicKey   string `json:"publicKey"`
					Fingerprint string `json:"fingerprint"`
					ShortID     string `json:"shortId"`
				} `json:"realitySettings"`
				TLSSettings struct {
					ServerName    string `json:"serverName"`
					Fingerprint   string `json:"fingerprint"`
					AllowInsecure bool   `json:"allowInsecure"`
				} `json:"tlsSettings"`
				WSSettings struct {
					Path    string            `json:"path"`
					Headers map[string]string `json:"headers"`
				} `json:"wsSettings"`
				GRPCSettings struct {
					ServiceName string `json:"serviceName"`
				} `json:"grpcSettings"`
			} `json:"streamSettings"`
		} `json:"outbounds"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return ""
	}
	for _, ob := range cfg.Outbounds {
		if ob.Protocol != "vless" || len(ob.Settings.Vnext) == 0 || len(ob.Settings.Vnext[0].Users) == 0 {
			continue
		}
		v := ob.Settings.Vnext[0]
		user := v.Users[0]
		if v.Address == "" || user.ID == "" {
			continue
		}
		q := url.Values{}
		enc := user.Encryption
		if enc == "" {
			enc = "none"
		}
		q.Set("encryption", enc)
		if user.Flow != "" {
			q.Set("flow", user.Flow)
		}
		network := strings.ToLower(ob.StreamSettings.Network)
		if network == "" {
			network = "tcp"
		}
		q.Set("type", network)
		security := strings.ToLower(ob.StreamSettings.Security)
		if security != "" {
			q.Set("security", security)
		}
		switch security {
		case "reality":
			rs := ob.StreamSettings.RealitySettings
			if rs.ServerName != "" {
				q.Set("sni", rs.ServerName)
			}
			if rs.PublicKey != "" {
				q.Set("pbk", rs.PublicKey)
			}
			if rs.Fingerprint != "" {
				q.Set("fp", rs.Fingerprint)
			}
			if rs.ShortID != "" {
				q.Set("sid", rs.ShortID)
			}
		case "tls":
			ts := ob.StreamSettings.TLSSettings
			if ts.ServerName != "" {
				q.Set("sni", ts.ServerName)
			}
			if ts.Fingerprint != "" {
				q.Set("fp", ts.Fingerprint)
			}
			if ts.AllowInsecure {
				q.Set("insecure", "1")
			}
		}
		switch network {
		case "ws":
			ws := ob.StreamSettings.WSSettings
			if ws.Path != "" {
				q.Set("path", ws.Path)
			}
			if host := ws.Headers["Host"]; host != "" {
				q.Set("host", host)
			}
		case "grpc":
			if sn := ob.StreamSettings.GRPCSettings.ServiceName; sn != "" {
				q.Set("serviceName", sn)
			}
		}
		u := url.URL{
			Scheme:   "vless",
			User:     url.User(user.ID),
			Host:     net.JoinHostPort(v.Address, strconv.Itoa(v.Port)),
			RawQuery: q.Encode(),
		}
		return u.String()
	}
	return ""
}
