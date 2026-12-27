package config

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// ManagedProcess represents one row in the processes table.
type ManagedProcess struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Location     string `json:"location"`      // Working directory
	Command      string `json:"command"`       // Command to execute
	Port         int    `json:"port"`          // Bound port
	StartupDelay int    `json:"startup_delay"` // Delay in seconds (default 0)
	AutoStart    bool   `json:"auto_start"`    // Managed by boot daemon
	PID          int    `json:"pid"`           // Active OS PID (0 if stopped)
	StartedAt    string `json:"started_at"`    // Timestamp when last spawned
	UpdatedAt    string `json:"updated_at"`    // Timestamp when last updated
}

// AppSettings represents the single settings configuration stored in SQLite.
type AppSettings struct {
	AIEnabled          bool   `json:"ai_enabled"`           // ON by default
	ErrorLogEnabled    bool   `json:"error_log_enabled"`    // Single error log ON/OFF
	ErrorReportEnabled bool   `json:"error_report_enabled"` // HTTP JSON forwarder ON/OFF
	ErrorReportURL     string `json:"error_report_url"`     // Custom HTTP endpoint
	LogDir             string `json:"log_dir"`              // Directory for saved logs
}

func DefaultDBPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".planb")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "planb.db"), nil
}

func DefaultSettings() AppSettings {
	home, _ := os.UserHomeDir()
	return AppSettings{
		AIEnabled:          true,
		ErrorLogEnabled:    true,
		ErrorReportEnabled: false,
		ErrorReportURL:     "",
		LogDir:             filepath.Join(home, ".planb", "logs"),
	}
}

// OpenStore opens SQLite with WAL, busy timeout, synchronous(NORMAL), and low-RAM cache (~256 KB).
func OpenStore(dbPath string) (*sql.DB, error) {
	if dbPath == "" {
		var err error
		dbPath, err = DefaultDBPath()
		if err != nil {
			return nil, err
		}
	}

	dsn := fmt.Sprintf(
		"file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=cache_size(-256)&_pragma=mmap_size(0)",
		filepath.ToSlash(dbPath),
	)

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Keep connection pool minimal for low RAM usage.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := initSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func initSchema(db *sql.DB) error {
	const schema = `
CREATE TABLE IF NOT EXISTS processes (
	id            TEXT PRIMARY KEY,
	name          TEXT UNIQUE NOT NULL,
	location      TEXT NOT NULL,
	command       TEXT NOT NULL,
	port          INTEGER NOT NULL DEFAULT 0,
	startup_delay INTEGER NOT NULL DEFAULT 0,
	auto_start    INTEGER NOT NULL DEFAULT 0,
	pid           INTEGER NOT NULL DEFAULT 0,
	started_at    TEXT NOT NULL DEFAULT '',
	updated_at    TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);`
	_, err := db.Exec(schema)
	return err
}

// SaveProcess inserts or updates a ManagedProcess by ID.
func SaveProcess(db *sql.DB, p ManagedProcess) error {
	auto := 0
	if p.AutoStart {
		auto = 1
	}
	const q = `
INSERT INTO processes (id, name, location, command, port, startup_delay, auto_start, pid, started_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(id) DO UPDATE SET
	name=excluded.name,
	location=excluded.location,
	command=excluded.command,
	port=excluded.port,
	startup_delay=excluded.startup_delay,
	auto_start=excluded.auto_start,
	pid=excluded.pid,
	started_at=excluded.started_at,
	updated_at=CURRENT_TIMESTAMP;`
	_, err := db.Exec(q, p.ID, p.Name, p.Location, p.Command, p.Port, p.StartupDelay, auto, p.PID, p.StartedAt)
	return err
}

// UpdatePID writes ONLY once a process actually spawns or stops (zero writes during delay).
func UpdatePID(db *sql.DB, id string, pid int) error {
	startedAt := ""
	if pid > 0 {
		startedAt = time.Now().Format("2006-01-02 15:04:05")
	}
	_, err := db.Exec(
		`UPDATE processes SET pid = ?, started_at = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
		pid, startedAt, id,
	)
	return err
}

// Direct single-field atomic UPDATE helpers (no read-modify-write round trips).
func UpdatePort(db *sql.DB, idOrName string, port int) error {
	_, err := db.Exec(
		`UPDATE processes SET port = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? OR name = ?`,
		port, idOrName, idOrName,
	)
	return err
}

func UpdateCommand(db *sql.DB, idOrName, cmd string) error {
	_, err := db.Exec(
		`UPDATE processes SET command = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? OR name = ?`,
		cmd, idOrName, idOrName,
	)
	return err
}

func UpdateLocation(db *sql.DB, idOrName, loc string) error {
	_, err := db.Exec(
		`UPDATE processes SET location = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? OR name = ?`,
		loc, idOrName, idOrName,
	)
	return err
}

func UpdateStartupDelay(db *sql.DB, idOrName string, seconds int) error {
	res, err := db.Exec(
		`UPDATE processes SET startup_delay = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? COLLATE NOCASE OR name = ? COLLATE NOCASE`,
		seconds, idOrName, idOrName,
	)
	if err != nil {
		return err
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return fmt.Errorf("process '%s' not found", idOrName)
	}
	return nil
}

func UpdateAutoStart(db *sql.DB, idOrName string, enabled bool) error {
	val := 0
	if enabled {
		val = 1
	}
	_, err := db.Exec(
		`UPDATE processes SET auto_start = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? OR name = ?`,
		val, idOrName, idOrName,
	)
	return err
}

// ListProcesses returns all saved managed processes.
func ListProcesses(db *sql.DB) ([]ManagedProcess, error) {
	rows, err := db.Query(`SELECT id, name, location, command, port, startup_delay, auto_start, pid, started_at, updated_at FROM processes ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ManagedProcess
	for rows.Next() {
		var p ManagedProcess
		var auto int
		if err := rows.Scan(&p.ID, &p.Name, &p.Location, &p.Command, &p.Port, &p.StartupDelay, &auto, &p.PID, &p.StartedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		p.AutoStart = auto == 1
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetProcess returns a single managed process by ID or Name.
func GetProcess(db *sql.DB, idOrName string) (ManagedProcess, error) {
	var p ManagedProcess
	var auto int
	err := db.QueryRow(
		`SELECT id, name, location, command, port, startup_delay, auto_start, pid, started_at, updated_at
		 FROM processes WHERE id = ? OR name = ? LIMIT 1`,
		idOrName, idOrName,
	).Scan(&p.ID, &p.Name, &p.Location, &p.Command, &p.Port, &p.StartupDelay, &auto, &p.PID, &p.StartedAt, &p.UpdatedAt)
	if err != nil {
		return p, err
	}
	p.AutoStart = auto == 1
	return p, nil
}

// DeleteProcess removes a process by ID or Name.
func DeleteProcess(db *sql.DB, idOrName string) error {
	_, err := db.Exec(`DELETE FROM processes WHERE id = ? OR name = ?`, idOrName, idOrName)
	return err
}

// LoadSettingsSQL reads settings from SQLite, falling back to defaults for missing keys.
func LoadSettingsSQL(db *sql.DB) (AppSettings, error) {
	s := DefaultSettings()
	rows, err := db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return s, err
	}
	defer rows.Close()

	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return s, err
		}
		switch k {
		case "ai_enabled":
			s.AIEnabled = v == "true"
		case "error_log_enabled":
			s.ErrorLogEnabled = v == "true"
		case "error_report_enabled":
			s.ErrorReportEnabled = v == "true"
		case "error_report_url":
			s.ErrorReportURL = v
		case "log_dir":
			if v != "" {
				s.LogDir = v
			}
		}
	}
	return s, rows.Err()
}

// SaveSettingsSQL persists all settings atomically.
func SaveSettingsSQL(db *sql.DB, s AppSettings) error {
	pairs := map[string]string{
		"ai_enabled":           fmt.Sprintf("%t", s.AIEnabled),
		"error_log_enabled":    fmt.Sprintf("%t", s.ErrorLogEnabled),
		"error_report_enabled": fmt.Sprintf("%t", s.ErrorReportEnabled),
		"error_report_url":     s.ErrorReportURL,
		"log_dir":              s.LogDir,
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	for k, v := range pairs {
		if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}
