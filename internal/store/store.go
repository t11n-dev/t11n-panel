// Package store is the panel's persistence for apps, sites, cron jobs,
// deploy history and settings. Specs are stored as JSON.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"t11n/panel/internal/apps"
	"t11n/panel/internal/cron"
	"t11n/panel/internal/sites"
)

var ErrNotFound = errors.New("not found")

type Store struct{ DB *sql.DB }

func now() int64 { return time.Now().Unix() }

// --- settings ---------------------------------------------------------

func (s *Store) Setting(ctx context.Context, key string) string {
	var v string
	s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	return v
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// --- apps -------------------------------------------------------------

type App struct {
	ID           int64     `json:"id"`
	Spec         apps.Spec `json:"spec"`
	WebhookToken string    `json:"-"`
	CreatedAt    int64     `json:"created_at"`
	UpdatedAt    int64     `json:"updated_at"`
}

func scanApp(row interface{ Scan(...any) error }) (App, error) {
	var a App
	var spec string
	if err := row.Scan(&a.ID, &spec, &a.WebhookToken, &a.CreatedAt, &a.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return a, ErrNotFound
		}
		return a, err
	}
	return a, json.Unmarshal([]byte(spec), &a.Spec)
}

func (s *Store) Apps(ctx context.Context) ([]App, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, spec, webhook_token, created_at, updated_at FROM apps ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []App
	for rows.Next() {
		a, err := scanApp(rows)
		if err != nil {
			return nil, err
		}
		res = append(res, a)
	}
	return res, rows.Err()
}

func (s *Store) App(ctx context.Context, name string) (App, error) {
	return scanApp(s.DB.QueryRowContext(ctx, `SELECT id, spec, webhook_token, created_at, updated_at FROM apps WHERE name = ?`, name))
}

func (s *Store) CreateApp(ctx context.Context, spec apps.Spec, token string) error {
	b, _ := json.Marshal(spec)
	_, err := s.DB.ExecContext(ctx, `INSERT INTO apps (name, spec, webhook_token, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		spec.Name, string(b), token, now(), now())
	return err
}

func (s *Store) UpdateApp(ctx context.Context, spec apps.Spec) error {
	b, _ := json.Marshal(spec)
	_, err := s.DB.ExecContext(ctx, `UPDATE apps SET spec = ?, updated_at = ? WHERE name = ?`, string(b), now(), spec.Name)
	return err
}

func (s *Store) SetWebhookToken(ctx context.Context, name, token string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE apps SET webhook_token = ? WHERE name = ?`, token, name)
	return err
}

func (s *Store) DeleteApp(ctx context.Context, name string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM apps WHERE name = ?`, name)
	if err == nil {
		s.DB.ExecContext(ctx, `DELETE FROM deploys WHERE app = ?`, name)
	}
	return err
}

// --- deploys ----------------------------------------------------------

type Deploy struct {
	ID         int64  `json:"id"`
	App        string `json:"app"`
	Trigger    string `json:"trigger"`
	Status     string `json:"status"`
	TaskID     string `json:"task_id"`
	Log        string `json:"log,omitempty"`
	StartedAt  int64  `json:"started_at"`
	FinishedAt int64  `json:"finished_at"`
}

func (s *Store) StartDeploy(ctx context.Context, app, trigger, taskID string) (int64, error) {
	r, err := s.DB.ExecContext(ctx, `INSERT INTO deploys (app, trigger, status, task_id, started_at) VALUES (?, ?, 'running', ?, ?)`,
		app, trigger, taskID, now())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) FinishDeploy(ctx context.Context, id int64, status, log string) error {
	if len(log) > 256*1024 {
		log = log[len(log)-256*1024:]
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE deploys SET status = ?, log = ?, finished_at = ? WHERE id = ?`, status, log, now(), id)
	if err == nil { // keep the last 30 per app
		s.DB.ExecContext(ctx, `DELETE FROM deploys WHERE app = (SELECT app FROM deploys WHERE id = ?)
			AND id NOT IN (SELECT id FROM deploys WHERE app = (SELECT app FROM deploys WHERE id = ?) ORDER BY id DESC LIMIT 30)`, id, id)
	}
	return err
}

func (s *Store) Deploys(ctx context.Context, app string) ([]Deploy, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, app, trigger, status, task_id, started_at, finished_at FROM deploys WHERE app = ? ORDER BY id DESC LIMIT 30`, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []Deploy
	for rows.Next() {
		var d Deploy
		if err := rows.Scan(&d.ID, &d.App, &d.Trigger, &d.Status, &d.TaskID, &d.StartedAt, &d.FinishedAt); err != nil {
			return nil, err
		}
		res = append(res, d)
	}
	return res, rows.Err()
}

func (s *Store) DeployLog(ctx context.Context, app string, id int64) (string, error) {
	var log string
	err := s.DB.QueryRowContext(ctx, `SELECT log FROM deploys WHERE id = ? AND app = ?`, id, app).Scan(&log)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return log, err
}

// MarkStaleDeploys flags deploys left "running" by a panel restart.
func (s *Store) MarkStaleDeploys(ctx context.Context) {
	s.DB.ExecContext(ctx, `UPDATE deploys SET status = 'failed', finished_at = ? WHERE status = 'running'`, now())
}

// --- sites ------------------------------------------------------------

type Site struct {
	ID        int64      `json:"id"`
	Spec      sites.Spec `json:"spec"`
	CreatedAt int64      `json:"created_at"`
	UpdatedAt int64      `json:"updated_at"`
}

func scanSite(row interface{ Scan(...any) error }) (Site, error) {
	var x Site
	var spec string
	if err := row.Scan(&x.ID, &spec, &x.CreatedAt, &x.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return x, ErrNotFound
		}
		return x, err
	}
	return x, json.Unmarshal([]byte(spec), &x.Spec)
}

func (s *Store) Sites(ctx context.Context) ([]Site, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, spec, created_at, updated_at FROM sites ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []Site
	for rows.Next() {
		x, err := scanSite(rows)
		if err != nil {
			return nil, err
		}
		res = append(res, x)
	}
	return res, rows.Err()
}

func (s *Store) Site(ctx context.Context, name string) (Site, error) {
	return scanSite(s.DB.QueryRowContext(ctx, `SELECT id, spec, created_at, updated_at FROM sites WHERE name = ?`, name))
}

func (s *Store) SaveSite(ctx context.Context, spec sites.Spec) error {
	spec.Email = "" // resolved from settings at apply time
	b, _ := json.Marshal(spec)
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sites (name, spec, created_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET spec = excluded.spec, updated_at = excluded.updated_at`, spec.Name, string(b), now(), now())
	return err
}

func (s *Store) DeleteSite(ctx context.Context, name string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sites WHERE name = ?`, name)
	return err
}

// --- cron -------------------------------------------------------------

func (s *Store) CronJobs(ctx context.Context) ([]cron.Job, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, schedule, user, command, enabled FROM cron_jobs ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []cron.Job
	for rows.Next() {
		var j cron.Job
		if err := rows.Scan(&j.ID, &j.Name, &j.Schedule, &j.User, &j.Command, &j.Enabled); err != nil {
			return nil, err
		}
		res = append(res, j)
	}
	return res, rows.Err()
}

func (s *Store) CronJob(ctx context.Context, id int64) (cron.Job, error) {
	var j cron.Job
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, schedule, user, command, enabled FROM cron_jobs WHERE id = ?`, id).
		Scan(&j.ID, &j.Name, &j.Schedule, &j.User, &j.Command, &j.Enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNotFound
	}
	return j, err
}

func (s *Store) SaveCronJob(ctx context.Context, j cron.Job) (int64, error) {
	if j.ID == 0 {
		r, err := s.DB.ExecContext(ctx, `INSERT INTO cron_jobs (name, schedule, user, command, enabled, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			j.Name, j.Schedule, j.User, j.Command, j.Enabled, now())
		if err != nil {
			return 0, err
		}
		return r.LastInsertId()
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE cron_jobs SET name = ?, schedule = ?, user = ?, command = ?, enabled = ? WHERE id = ?`,
		j.Name, j.Schedule, j.User, j.Command, j.Enabled, j.ID)
	return j.ID, err
}

func (s *Store) DeleteCronJob(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM cron_jobs WHERE id = ?`, id)
	return err
}

// --- audit ------------------------------------------------------------

type AuditEntry struct {
	ID        int64  `json:"id"`
	User      string `json:"user"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	IP        string `json:"ip"`
	CreatedAt int64  `json:"created_at"`
}

func (s *Store) Audit(ctx context.Context, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, COALESCE(u.username, 'system'), a.action, a.target, a.ip, a.created_at
		FROM audit_log a LEFT JOIN users u ON u.id = a.user_id ORDER BY a.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []AuditEntry
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.User, &e.Action, &e.Target, &e.IP, &e.CreatedAt); err != nil {
			return nil, err
		}
		res = append(res, e)
	}
	return res, rows.Err()
}

// PruneAudit keeps the audit log bounded (VPS disks are small).
func (s *Store) PruneAudit(ctx context.Context) {
	s.DB.ExecContext(ctx, `DELETE FROM audit_log WHERE created_at < ?`, time.Now().AddDate(0, 0, -180).Unix())
}
