package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 与选点报告共用 reports.db。参数逐列存储，只有订阅地址列表需要序列化。
const settingsColumns = `proto, country, subscribe_urls, default_node_link, top_count,
    download_size_mb, download_timeout_sec, max_latency_ms, select_interval_min,
    server_url, latency_url, workers, tcp_test, probe_latency_fast_ms, probe_loss_fast,
    probe_latency_full_ms, probe_loss_full, probe_min_speed_bps, web_listen, lan_pac, pac_token`

func (s *ReportStore) readConfig() (appConfig, error) {
	var c appConfig
	var urls string
	err := s.db.QueryRow(`SELECT `+settingsColumns+` FROM settings WHERE id=1`).Scan(
		&c.Proto, &c.Country, &urls, &c.DefaultNodeLink, &c.Top, &c.DownloadSizeMB,
		&c.DownloadTimeoutS, &c.MaxLatencyMS, &c.SelectIntervalMin, &c.ServerURL,
		&c.LatencyURL, &c.Workers, &c.TCPTest, &c.ProbeLatencyFastMs, &c.ProbeLossFast,
		&c.ProbeLatencyFullMs, &c.ProbeLossFull, &c.ProbeMinSpeedBps, &c.WebListen, &c.LanPAC, &c.WebToken)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal([]byte(urls), &c.SubscribeURLs); err != nil {
		return c, err
	}
	if msg := validateConfig(c); msg != "" {
		return c, errors.New(msg)
	}
	return c, nil
}

func (s *ReportStore) saveConfig(c appConfig) error {
	if msg := validateConfig(c); msg != "" {
		return errors.New(msg)
	}
	urls, err := json.Marshal(c.SubscribeURLs)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT OR REPLACE INTO settings(id, `+settingsColumns+`)
        VALUES(1, ?,?,?,?,?, ?,?,?,?,?, ?,?,?,?,?, ?,?,?,?,?, ?)`,
		c.Proto, c.Country, string(urls), c.DefaultNodeLink, c.Top, c.DownloadSizeMB,
		c.DownloadTimeoutS, c.MaxLatencyMS, c.SelectIntervalMin, c.ServerURL,
		c.LatencyURL, c.Workers, c.TCPTest, c.ProbeLatencyFastMs, c.ProbeLossFast,
		c.ProbeLatencyFullMs, c.ProbeLossFull, c.ProbeMinSpeedBps, c.WebListen, c.LanPAC, c.WebToken)
	return err
}

func (s *ReportStore) savePACToken(token string) error {
	_, err := s.db.Exec("UPDATE settings SET pac_token=? WHERE id=1", token)
	return err
}

// 初始化时仅在数据库没有参数的情况下导入旧文件。写入成功后才删除旧文件。
func (s *ReportStore) initConfig(dir string) (appConfig, error) {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS settings (
        id INTEGER PRIMARY KEY CHECK(id=1),
        proto TEXT NOT NULL, country TEXT NOT NULL, subscribe_urls TEXT NOT NULL,
        default_node_link TEXT NOT NULL, top_count INTEGER NOT NULL, download_size_mb INTEGER NOT NULL,
        download_timeout_sec INTEGER NOT NULL, max_latency_ms INTEGER NOT NULL, select_interval_min INTEGER NOT NULL,
        server_url TEXT NOT NULL, latency_url TEXT NOT NULL, workers INTEGER NOT NULL, tcp_test INTEGER NOT NULL,
        probe_latency_fast_ms INTEGER NOT NULL, probe_loss_fast REAL NOT NULL,
        probe_latency_full_ms INTEGER NOT NULL, probe_loss_full REAL NOT NULL, probe_min_speed_bps REAL NOT NULL,
        web_listen TEXT NOT NULL, lan_pac INTEGER NOT NULL, pac_token TEXT NOT NULL
    )`)
	if err != nil {
		return appConfig{}, err
	}
	c, err := s.readConfig()
	if !errors.Is(err, sql.ErrNoRows) {
		return c, err
	}

	c = defaultConfig()
	legacy := filepath.Join(dir, "xpilot.json")
	data, err := os.ReadFile(legacy)
	migrate := err == nil
	if migrate {
		old := struct {
			*appConfig
			Token string `json:"webToken"`
		}{appConfig: &c}
		if err := json.Unmarshal(data, &old); err != nil {
			return c, fmt.Errorf("导入旧参数失败: %w", err)
		}
		c.WebToken = old.Token
		c.Country = normalizeCountry(c.Country)
		if !validCountryFilter(c.Country) {
			c.Country = CountryAll
		}
		if strings.EqualFold(strings.TrimSpace(c.Proto), "vless") {
			c.Proto = "vless"
		} else {
			// 旧版可填其他协议，升级后用“全部”保留这些节点。
			c.Proto = "all"
		}
		// 不把旧版指定的单个网卡地址自动扩展到所有网卡。
		if c.WebListen != "0.0.0.0" && c.WebListen != "::" {
			c.WebListen = "127.0.0.1"
		} else {
			c.WebListen = "0.0.0.0"
		}
	} else if !os.IsNotExist(err) {
		return c, err
	}
	if err := s.saveConfig(c); err != nil {
		return c, err
	}
	if migrate {
		if err := os.Remove(legacy); err != nil {
			fmt.Printf("参数已迁移，清理旧文件失败: %v\n", err)
		}
	}
	return c, nil
}
