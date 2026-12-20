package app

// 选点报告的 SQLite 持久化。
//
// 每次选点完成后把 reportData 转成 JSON 友好的 reportView 写入 data 字段，
// 同时把常用筛选字段（时间、胜者、是否成功、节点数等）单独存列，方便列表查询。
// 控制台「选点报告」页面通过 /api/reports 与 /api/report 读取。

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite" // 纯 Go SQLite 驱动，适合 CGO_ENABLED=0 的桌面构建
)

// 运行期唯一的 SQLite 数据库文件名：用户参数与选点报告共用同一个库。
// 旧版叫 reports.db，启动时自动改名迁移，历史数据不丢。
const (
	dbFileName       = "xpilot.db"
	legacyDBFileName = "reports.db"
)

// migrateLegacyDB 把旧版 reports.db 改名为 xpilot.db。
// 仅在旧文件存在且新文件不存在时改名（含 WAL / SHM 边车文件），绝不覆盖现有数据。
func migrateLegacyDB(baseDir string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		renameIfBothAbsent(
			filepath.Join(baseDir, legacyDBFileName+suffix),
			filepath.Join(baseDir, dbFileName+suffix))
	}
}

type reportSummary struct {
	ID          int64     `json:"id"`
	Started     time.Time `json:"started"`
	Finished    time.Time `json:"finished"`
	DurationSec float64   `json:"durationSec"`
	Winner      string    `json:"winner"`
	OK          bool      `json:"ok"`
	Error       string    `json:"error"`
	NodeCount   int       `json:"nodeCount"`
}

// ReportStore 是进程内唯一的报告数据库句柄。
type ReportStore struct {
	mu sync.Mutex
	db *sql.DB
}

// OpenReportStore 打开（并在需要时创建）SQLite 数据库文件。
func OpenReportStore(path string) (*ReportStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// SQLite 单写者，限制连接数避免 database is locked；WAL 提升读写并发。
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=3000;`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS reports (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		started TEXT NOT NULL,
		finished TEXT NOT NULL,
		duration_sec REAL NOT NULL,
		winner TEXT NOT NULL DEFAULT '',
		ok INTEGER NOT NULL,
		err_text TEXT NOT NULL DEFAULT '',
		node_count INTEGER NOT NULL DEFAULT 0,
		data TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, err
	}
	// PAC 域名清单也放进同一个库，按插入顺序返回（id 即排序依据）。
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS pac_domains (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		domain TEXT NOT NULL UNIQUE COLLATE NOCASE
	)`); err != nil {
		db.Close()
		return nil, err
	}
	return &ReportStore{db: db}, nil
}

func (s *ReportStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Close()
}

// ---------- PAC 域名清单 ----------

// listPACDomains 返回域名清单（按插入顺序）。
func (s *ReportStore) listPACDomains() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT domain FROM pac_domains ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// addPACDomainRow 插入一个域名，重复时返回 (false, nil)。
func (s *ReportStore) addPACDomainRow(domain string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`INSERT OR IGNORE INTO pac_domains(domain) VALUES(?)`, domain)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// replacePACDomains 在单个事务内重建域名清单；失败时保留原清单。
func (s *ReportStore) replacePACDomains(domains []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM pac_domains`); err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT OR IGNORE INTO pac_domains(domain) VALUES(?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, d := range domains {
		if _, err := stmt.Exec(d); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Save 写入一份报告，返回新记录 id。
func (s *ReportStore) Save(v reportView) (int64, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`INSERT INTO reports(started, finished, duration_sec, winner, ok, err_text, node_count, data)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		v.Started.Format(time.RFC3339Nano),
		v.Finished.Format(time.RFC3339Nano),
		v.DurationSec,
		v.Winner,
		boolInt(v.OK),
		v.Error,
		len(v.Nodes),
		string(data),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// List 返回最近的报告摘要（新记录在前）。
func (s *ReportStore) List(limit int) ([]reportSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(
		`SELECT id, started, finished, duration_sec, winner, ok, err_text, node_count
		 FROM reports ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]reportSummary, 0, limit)
	for rows.Next() {
		var (
			item         reportSummary
			started, fin string
			okInt        int
		)
		if err := rows.Scan(&item.ID, &started, &fin, &item.DurationSec, &item.Winner, &okInt, &item.Error, &item.NodeCount); err != nil {
			return nil, err
		}
		item.OK = okInt != 0
		item.Started = parseReportTime(started)
		item.Finished = parseReportTime(fin)
		out = append(out, item)
	}
	return out, rows.Err()
}

// Get 按 id 读取完整报告；不存在时返回 (nil, nil)。
func (s *ReportStore) Get(id int64) (*reportView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var data string
	err := s.db.QueryRow(`SELECT data FROM reports WHERE id = ?`, id).Scan(&data)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var v reportView
	if err := json.Unmarshal([]byte(data), &v); err != nil {
		return nil, err
	}
	v.ID = id
	return &v, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func parseReportTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
