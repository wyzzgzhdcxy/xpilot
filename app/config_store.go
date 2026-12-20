package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

const createSettings = `CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY NOT NULL,
    value TEXT NOT NULL
)`

const upsertSetting = `INSERT INTO settings(key, value) VALUES (?, ?)
    ON CONFLICT(key) DO UPDATE SET value=excluded.value WHERE settings.value<>excluded.value`

// 参数名与接口字段一致。PAC 令牌只在数据库内保存，不对参数接口公开。
func (c *appConfig) settingFields() map[string]any {
	v := reflect.ValueOf(c).Elem()
	fields := map[string]any{"pacToken": &c.WebToken}
	for i := 0; i < v.NumField(); i++ {
		key, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
		if key != "" && key != "-" {
			fields[key] = v.Field(i).Addr().Interface()
		}
	}
	return fields
}

func (s *ReportStore) readConfig() (appConfig, error) {
	c := defaultConfig()
	fields := c.settingFields()
	rows, err := s.db.Query("SELECT key, value FROM settings")
	if err != nil {
		return c, err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return c, err
		}
		field, ok := fields[key]
		if !ok {
			continue
		}
		found = true
		if str, ok := field.(*string); ok {
			*str = value
		} else if err := json.Unmarshal([]byte(value), field); err != nil {
			return c, fmt.Errorf("参数 %s 格式错误: %w", key, err)
		}
	}
	if err := rows.Err(); err != nil {
		return c, err
	}
	if !found {
		return c, sql.ErrNoRows
	}
	if msg := validateConfig(c); msg != "" {
		return c, errors.New(msg)
	}
	return c, nil
}

func (s *ReportStore) saveConfig(c appConfig) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := writeSettings(tx, c); err != nil {
		return err
	}
	return tx.Commit()
}

func writeSettings(tx *sql.Tx, c appConfig) error {
	if msg := validateConfig(c); msg != "" {
		return errors.New(msg)
	}
	stmt, err := tx.Prepare(upsertSetting)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for key, field := range c.settingFields() {
		// 文本直接保存，数值、布尔值和订阅地址数组按各自类型编码。
		var value string
		if str, ok := field.(*string); ok {
			value = *str
		} else {
			data, err := json.Marshal(field)
			if err != nil {
				return err
			}
			value = string(data)
		}
		if _, err := stmt.Exec(key, value); err != nil {
			return fmt.Errorf("保存参数 %s 失败: %w", key, err)
		}
	}
	return nil
}

func (s *ReportStore) savePACToken(token string) error {
	_, err := s.db.Exec(upsertSetting, "pacToken", token)
	return err
}

// getSetting 读取单个参数；ok=false 表示没有这个键（不是错误）。
func (s *ReportStore) getSetting(key string) (value string, ok bool, err error) {
	err = s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return value, true, err
}

// setSetting 写入单个参数，复用参数表的 upsert 语义。
func (s *ReportStore) setSetting(key, value string) error {
	_, err := s.db.Exec(upsertSetting, key, value)
	return err
}

// 在同一事务内读取旧行、替换表结构并写入全部键值。任一步失败都保留原表。
func (s *ReportStore) ensureSettings() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('settings') WHERE name='id')`).Scan(&old); err != nil {
		return err
	}
	if !old {
		if _, err := tx.Exec(createSettings); err != nil {
			return err
		}
		return tx.Commit()
	}

	var count int
	if err := tx.QueryRow("SELECT count(*) FROM settings").Scan(&count); err != nil {
		return err
	}
	if count > 1 {
		return errors.New("旧参数表存在多条记录，已取消迁移")
	}
	var c appConfig
	if count == 1 {
		c, err = readLegacySettings(tx)
		if err != nil {
			return err
		}
	}
	if _, err := tx.Exec("DROP TABLE settings"); err != nil {
		return err
	}
	if _, err := tx.Exec(createSettings); err != nil {
		return err
	}
	if count == 1 {
		if err := writeSettings(tx, c); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const legacySettingsColumns = `proto, country, subscribe_urls, default_node_link, top_count,
    download_size_mb, download_timeout_sec, max_latency_ms, select_interval_min,
    server_url, latency_url, workers, tcp_test, probe_latency_fast_ms, probe_loss_fast,
    probe_latency_full_ms, probe_loss_full, probe_min_speed_bps, web_listen, lan_pac, pac_token`

func readLegacySettings(tx *sql.Tx) (appConfig, error) {
	var c appConfig
	var urls string
	err := tx.QueryRow(`SELECT `+legacySettingsColumns+` FROM settings WHERE id=1`).Scan(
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

// 初始化时仅在数据库没有参数的情况下导入旧文件。写入成功后才删除旧文件。
func (s *ReportStore) initConfig(dir string) (appConfig, error) {
	if err := s.ensureSettings(); err != nil {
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
