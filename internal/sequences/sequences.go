// Package sequences schedules batches for existing listmonk campaigns.
package sequences

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

//go:embed schema.sql
var schema string

type Service struct {
	db *sqlx.DB
}

func New(db *sqlx.DB) (*Service, error) {
	// Serialize concurrent first starts, including passive web replicas.
	tx, err := db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("SELECT pg_advisory_xact_lock(796163, 1);" + schema); err != nil {
		return nil, err
	}
	return &Service{db: db}, tx.Commit()
}

type Campaign struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ListID   int    `db:"list_id" json:"list_id"`
	ListName string `db:"list_name" json:"list_name"`
	Optin    string `json:"optin"`
	Status   string `json:"status"`
}

type Step struct {
	CampaignID int    `db:"campaign_id" json:"campaign_id"`
	ListID     int    `db:"list_id" json:"list_id"`
	Delay      int    `db:"delay_minutes" json:"delay_minutes"`
	Start      string `db:"window_start" json:"window_start"`
	End        string `db:"window_end" json:"window_end"`
}

type Sequence struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Timezone  string `json:"timezone"`
	Enabled   bool   `json:"enabled"`
	Steps     []Step `json:"steps"`
	Waiting   int    `json:"waiting"`
	Running   int    `json:"running"`
	Completed int    `json:"completed"`
	Stopped   int    `json:"stopped"`
}

type Enrollment struct {
	SequenceID   int       `db:"sequence_id" json:"sequence_id"`
	SubscriberID int       `db:"subscriber_id" json:"subscriber_id"`
	Email        string    `json:"email,omitempty"`
	EnrolledAt   time.Time `db:"enrolled_at" json:"enrolled_at"`
	Position     int       `json:"position"`
	DueAt        time.Time `db:"due_at" json:"due_at"`
	State        string    `json:"state"`
	Reason       string    `json:"reason,omitempty"`
}

var (
	ErrNotFound = errors.New("sequence or subscriber not found")
	ErrBusy     = errors.New("stop or finish outstanding enrollments before changing steps or deleting a sequence")
	ErrInvalid  = errors.New("invalid sequence")
	ErrBlocked  = errors.New("subscriber is not enabled")
)

// Only offer regular email campaigns with one live list. Recheck the binding
// on save and again before dispatch, since campaigns remain independently editable.
const candidates = `
 SELECT c.id,c.name,l.id AS list_id,l.name AS list_name,l.optin,c.status
 FROM campaigns c JOIN campaign_lists cl ON cl.campaign_id=c.id
 JOIN lists l ON l.id=cl.list_id
 WHERE c.type='regular' AND (c.messenger='email' OR c.messenger LIKE 'email-%')
 AND c.status IN ('draft','finished','running') AND l.status='active'
 AND NOT EXISTS (SELECT 1 FROM campaign_lists other WHERE other.campaign_id=c.id
                 AND other.list_id<>l.id)`

func (s *Service) Campaigns(ctx context.Context) ([]Campaign, error) {
	out := []Campaign{}
	err := s.db.SelectContext(ctx, &out, candidates+" ORDER BY c.name,c.id")
	return out, err
}

func (s *Service) List(ctx context.Context, id int) ([]Sequence, error) {
	out := []Sequence{}
	err := s.db.SelectContext(ctx, &out, `
 SELECT q.*, count(*) FILTER(WHERE e.state='waiting') AS waiting,
 count(*) FILTER(WHERE e.state='running') AS running,
 count(*) FILTER(WHERE e.state='completed') AS completed,
 count(*) FILTER(WHERE e.state='stopped') AS stopped
 FROM email_sequences q LEFT JOIN email_sequence_enrollments e ON e.sequence_id=q.id
 WHERE $1=0 OR q.id=$1 GROUP BY q.id ORDER BY q.id DESC`, id)
	if err != nil {
		return nil, err
	}
	if id != 0 && len(out) == 0 {
		return nil, ErrNotFound
	}
	var steps []struct {
		SequenceID int `db:"sequence_id"`
		Step
	}
	err = s.db.SelectContext(ctx, &steps, `
 SELECT sequence_id,coalesce(campaign_id,0) campaign_id,coalesce(list_id,0) list_id,delay_minutes,
 coalesce(to_char(window_start,'HH24:MI'),'') window_start,coalesce(to_char(window_end,'HH24:MI'),'') window_end
 FROM email_sequence_steps WHERE $1=0 OR sequence_id=$1 ORDER BY sequence_id DESC,position`, id)
	if err != nil {
		return nil, err
	}
	byID := map[int]*Sequence{}
	for i := range out {
		byID[out[i].ID] = &out[i]
	}
	for _, st := range steps {
		if q := byID[st.SequenceID]; q != nil {
			q.Steps = append(q.Steps, st.Step)
		}
	}
	return out, nil
}

func validate(q Sequence) error {
	if q.Name == "" || len(q.Name) > 500 || len(q.Steps) == 0 {
		return fmt.Errorf("%w: provide a name and at least one step", ErrInvalid)
	}
	seen := map[int]bool{}
	for i, st := range q.Steps {
		if st.CampaignID <= 0 || seen[st.CampaignID] {
			return fmt.Errorf("%w: choose a different campaign for each step", ErrInvalid)
		}
		seen[st.CampaignID] = true
		if st.Delay < 0 || st.Delay > 2147483647 || (i > 0 && st.Delay < q.Steps[i-1].Delay) {
			return fmt.Errorf("%w: delays must be non-negative and in order", ErrInvalid)
		}
		if st.Start != "" || st.End != "" {
			for _, v := range []string{st.Start, st.End} {
				if _, err := time.Parse("15:04", v); err != nil || len(v) != 5 || st.Start == st.End {
					return fmt.Errorf("%w: enter two different HH:MM times", ErrInvalid)
				}
			}
		}
	}
	return nil
}

func (s *Service) Save(ctx context.Context, id int, q Sequence) (int, error) {
	q.Name = strings.TrimSpace(q.Name)
	if q.Timezone == "" {
		q.Timezone = "UTC"
	}
	if err := validate(q); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var valid bool
	if err = tx.GetContext(ctx, &valid, "SELECT EXISTS(SELECT 1 FROM pg_timezone_names WHERE name=$1)", q.Timezone); err != nil {
		return 0, err
	}
	if !valid {
		return 0, fmt.Errorf("%w: unknown time zone", ErrInvalid)
	}
	if id == 0 {
		err = tx.GetContext(ctx, &id, "INSERT INTO email_sequences(name,timezone) VALUES($1,$2) RETURNING id", q.Name, q.Timezone)
	} else {
		if err = lockIdle(ctx, tx, id); err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM email_sequence_steps WHERE sequence_id=$1", id); err != nil {
			return 0, err
		}
		_, err = tx.ExecContext(ctx, "UPDATE email_sequences SET name=$2,timezone=$3 WHERE id=$1", id, q.Name, q.Timezone)
	}
	if err != nil {
		return 0, err
	}
	lists := map[int]bool{}
	for i, st := range q.Steps {
		var c Campaign
		err = tx.GetContext(ctx, &c, candidates+" AND c.id=$1 FOR SHARE OF c,l", st.CampaignID)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("%w: campaign %d needs one active list and an email messenger", ErrInvalid, st.CampaignID)
		}
		if err != nil {
			return 0, err
		}
		if lists[c.ListID] || (st.ListID != 0 && st.ListID != c.ListID) {
			return 0, fmt.Errorf("%w: each campaign must use its own list", ErrInvalid)
		}
		lists[c.ListID] = true
		_, err = tx.ExecContext(ctx, `INSERT INTO email_sequence_steps
   (sequence_id,position,campaign_id,list_id,delay_minutes,window_start,window_end)
   VALUES($1,$2,$3,$4,$5,NULLIF($6,'')::time,NULLIF($7,'')::time)`, id, i+1, c.ID, c.ListID, st.Delay, st.Start, st.End)
		if err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func lockIdle(ctx context.Context, tx *sqlx.Tx, id int) error {
	var busy bool
	if err := tx.GetContext(ctx, &id, "SELECT id FROM email_sequences WHERE id=$1 FOR UPDATE", id); err != nil {
		return found(err)
	}
	err := tx.GetContext(ctx, &busy, `SELECT EXISTS(SELECT 1 FROM email_sequence_enrollments WHERE sequence_id=$1 AND state IN ('waiting','running'))
 OR EXISTS(SELECT 1 FROM email_sequence_runs WHERE sequence_id=$1)`, id)
	if err != nil {
		return err
	}
	if busy {
		return ErrBusy
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id int) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = lockIdle(ctx, tx, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM email_sequences WHERE id=$1", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) Enable(ctx context.Context, id int, enabled bool) error {
	return found(s.db.GetContext(ctx, &id, "UPDATE email_sequences SET enabled=$2 WHERE id=$1 RETURNING id", id, enabled))
}

func found(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// Enroll is idempotent for a sequence and subscriber, including completed runs.
func (s *Service) Enroll(ctx context.Context, id, subscriberID int, email string) (Enrollment, error) {
	var out Enrollment
	email = strings.TrimSpace(email)
	if subscriberID < 0 || (subscriberID == 0) == (email == "") {
		return out, fmt.Errorf("%w: specify either subscriber_id or email", ErrInvalid)
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var delay int
	if err = tx.GetContext(ctx, &delay, `SELECT st.delay_minutes FROM email_sequences q JOIN email_sequence_steps st ON st.sequence_id=q.id
 WHERE q.id=$1 AND st.position=1 FOR SHARE OF q`, id); err != nil {
		return out, found(err)
	}
	var sub struct {
		ID     int
		Status string
	}
	if err = tx.GetContext(ctx, &sub, "SELECT id,status FROM subscribers WHERE id=$1 OR ($2<>'' AND lower(email)=lower($2)) FOR SHARE", subscriberID, email); err != nil {
		return out, found(err)
	}
	if sub.Status != "enabled" {
		return out, ErrBlocked
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO email_sequence_enrollments(sequence_id,subscriber_id,due_at)
 VALUES($1,$2,now()+make_interval(mins=>$3)) ON CONFLICT DO NOTHING`, id, sub.ID, delay); err != nil {
		return out, err
	}
	if err = tx.GetContext(ctx, &out, "SELECT * FROM email_sequence_enrollments WHERE sequence_id=$1 AND subscriber_id=$2", id, sub.ID); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *Service) Enrollments(ctx context.Context, id int, filter string) ([]Enrollment, error) {
	out := []Enrollment{}
	err := s.db.SelectContext(ctx, &out, `SELECT e.*,s.email FROM email_sequence_enrollments e JOIN subscribers s ON s.id=e.subscriber_id
 WHERE sequence_id=$1 AND ($2='' OR lower(s.email)=lower($2)) ORDER BY enrolled_at DESC LIMIT 100`, id, filter)
	return out, err
}

func (s *Service) Stop(ctx context.Context, id, sub int) error {
	return found(s.db.GetContext(ctx, &id, `UPDATE email_sequence_enrollments SET state='stopped',reason='manual'
 WHERE sequence_id=$1 AND subscriber_id=$2 AND state='waiting' RETURNING sequence_id`, id, sub))
}
