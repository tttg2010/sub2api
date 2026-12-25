// Package renewallog stores background OAuth renewal evidence, never credentials.
package renewallog

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

type Entry struct {
	CycleID      string     `json:"cycle_id"`
	AccountID    int64      `json:"account_id"`
	AccountName  string     `json:"account_name"`
	Platform     string     `json:"platform"`
	Status       string     `json:"status"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	OldExpiresAt *time.Time `json:"old_expires_at"`
	NewExpiresAt *time.Time `json:"new_expires_at"`
	Reason       string     `json:"reason"`
}

// Every write has its own short deadline so audit failure cannot stop renewal.
func (s *Store) Start(ctx context.Context, id, worker string, deadline time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := s.db.ExecContext(ctx, `INSERT INTO oauth_renewal_cycles
 (id,worker,deadline_at,total_accounts,oauth_accounts,error_accounts)
 SELECT $1,$2,$3,count(*),count(*) FILTER (WHERE type IN ('oauth','setup-token')),
 count(*) FILTER (WHERE status='error') FROM accounts WHERE deleted_at IS NULL`, id, worker, deadline)
	return err
}

func (s *Store) Put(ctx context.Context, e Entry) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := s.db.ExecContext(ctx, `INSERT INTO oauth_renewal_entries
 (cycle_id,account_id,account_name,platform,status,started_at,finished_at,old_expires_at,new_expires_at,reason)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
 ON CONFLICT (cycle_id,account_id) DO UPDATE SET status=EXCLUDED.status,
 finished_at=EXCLUDED.finished_at,new_expires_at=EXCLUDED.new_expires_at,reason=EXCLUDED.reason`,
		e.CycleID, e.AccountID, e.AccountName, e.Platform, e.Status, e.StartedAt, e.FinishedAt, e.OldExpiresAt, e.NewExpiresAt, e.Reason)
	return err
}

func (s *Store) Finish(ctx context.Context, id, status, reason string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := s.db.ExecContext(ctx, `UPDATE oauth_renewal_cycles SET status=$2,reason=$3,finished_at=clock_timestamp() WHERE id=$1`, id, status, reason)
	return err
}

// Bounded retention work runs off the gateway path. Recent and running cycles are never removed.
func (s *Store) Prune(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := s.db.ExecContext(ctx, `DELETE FROM oauth_renewal_cycles WHERE id IN
 (SELECT id FROM oauth_renewal_cycles WHERE started_at < now()-interval '90 days' AND deadline_at < now()
 ORDER BY started_at LIMIT 25)`)
	return err
}

type Filter struct {
	Page      int
	Size      int
	CycleID   string
	AccountID int64
	Status    string
	Start     *time.Time
	End       *time.Time
}

type Page struct {
	Items    []json.RawMessage `json:"items"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}

func (s *Store) Summary(ctx context.Context) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var out []byte
	err := s.db.QueryRowContext(ctx, `SELECT jsonb_build_object(
 'observed_at',clock_timestamp(),
 'total_accounts',(SELECT count(*) FROM accounts WHERE deleted_at IS NULL),
 'oauth_accounts',(SELECT count(*) FROM accounts WHERE deleted_at IS NULL AND type IN ('oauth','setup-token')),
 'error_accounts',(SELECT count(*) FROM accounts WHERE deleted_at IS NULL AND status='error'),
 'success_24h',count(*) FILTER (WHERE status='success'),
 'renewed_accounts_24h',count(DISTINCT account_id) FILTER (WHERE status='success'),
 'failed_24h',count(*) FILTER (WHERE status='failed'),
 'failed_accounts_24h',count(DISTINCT account_id) FILTER (WHERE status='failed'),
 'history_since',(SELECT min(started_at) FROM oauth_renewal_cycles)
 ) FROM oauth_renewal_entries WHERE started_at >= now()-interval '24 hours'`).Scan(&out)
	return json.RawMessage(out), err
}

const cycleState = `CASE WHEN c.status='running' AND c.deadline_at < now() THEN 'interrupted' ELSE c.status END`
const entryState = `CASE WHEN e.status='running' AND (c.status<>'running' OR c.deadline_at<now()) THEN 'interrupted' ELSE e.status END`

func (s *Store) Cycles(ctx context.Context, f Filter) (*Page, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	where := ` FROM oauth_renewal_cycles c WHERE ($1::timestamptz IS NULL OR c.started_at >= $1) AND ($2::timestamptz IS NULL OR c.started_at <= $2)`
	p := &Page{Items: []json.RawMessage{}, Page: f.Page, PageSize: f.Size}
	if err := s.db.QueryRowContext(ctx, `SELECT count(*)`+where, f.Start, f.End).Scan(&p.Total); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT to_jsonb(c)||jsonb_build_object('status',`+cycleState+`,
 'counts',(SELECT jsonb_build_object('checked',count(*),
 'success',count(*) FILTER (WHERE status='success'),'failed',count(*) FILTER (WHERE status='failed'),
 'skipped',count(*) FILTER (WHERE status='skipped'),'not_due',count(*) FILTER (WHERE status='not_due'),
 'running',count(*) FILTER (WHERE status IN ('running','interrupted'))) FROM oauth_renewal_entries WHERE cycle_id=c.id))`+where+
		` ORDER BY c.started_at DESC,c.id LIMIT $3 OFFSET $4`, f.Start, f.End, f.Size, (f.Page-1)*f.Size)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		if err = rows.Scan(&b); err != nil {
			return nil, err
		}
		p.Items = append(p.Items, json.RawMessage(b))
	}
	return p, rows.Err()
}

func (s *Store) Entries(ctx context.Context, f Filter) (*Page, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	where := ` FROM oauth_renewal_entries e JOIN oauth_renewal_cycles c ON c.id=e.cycle_id
 WHERE ($1::text='' OR e.cycle_id::text=$1) AND ($2::bigint=0 OR e.account_id=$2)
 AND ($3::text='' OR ` + entryState + `=$3)
 AND ($4::timestamptz IS NULL OR e.started_at >= $4) AND ($5::timestamptz IS NULL OR e.started_at <= $5)`
	args := []any{f.CycleID, f.AccountID, f.Status, f.Start, f.End}
	p := &Page{Items: []json.RawMessage{}, Page: f.Page, PageSize: f.Size}
	if err := s.db.QueryRowContext(ctx, `SELECT count(*)`+where, args...).Scan(&p.Total); err != nil {
		return nil, err
	}
	args = append(args, f.Size, (f.Page-1)*f.Size)
	rows, err := s.db.QueryContext(ctx, `SELECT to_jsonb(e)||jsonb_build_object('status',`+entryState+`)`+where+
		` ORDER BY e.started_at DESC,e.account_id LIMIT $6 OFFSET $7`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		if err = rows.Scan(&b); err != nil {
			return nil, err
		}
		p.Items = append(p.Items, json.RawMessage(b))
	}
	return p, rows.Err()
}
