package sequences

import (
	"context"
	"log"
	"time"

	"github.com/jmoiron/sqlx"
)

// Run is started only by active listmonk processes. The transaction lock also
// protects against overlapping scheduler ticks on different machines.
func (s *Service) Run(ctx context.Context, logger *log.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.Tick(ctx); err != nil && ctx.Err() == nil {
				logger.Printf("email sequences: %v", err)
			}
		}
	}
}

func (s *Service) Tick(ctx context.Context) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Most installations have nothing due. Keep idle polling to two
	// existence checks and take the transaction lock only when needed.
	var ready bool
	if err = tx.GetContext(ctx, &ready, `SELECT CASE WHEN
 EXISTS(SELECT 1 FROM email_sequence_runs) OR
 EXISTS(SELECT 1 FROM email_sequence_enrollments WHERE state='waiting' AND due_at<=now())
 THEN pg_try_advisory_xact_lock(796163, 2) ELSE false END`); err != nil || !ready {
		return err
	}

	// Retire finished batches even if their sequence has been paused. Every
	// next due time is relative to enrollment, never to the previous send.
	if _, err = tx.ExecContext(ctx, `
 WITH ended AS (
  DELETE FROM email_sequence_runs r
  WHERE NOT EXISTS (SELECT 1 FROM campaigns c WHERE c.id=r.campaign_id AND c.status IN ('running','paused','scheduled'))
  RETURNING r.*
 ), finished AS (
  UPDATE campaigns c SET last_subscriber_id=greatest(c.last_subscriber_id,r.previous_cursor)
  FROM ended r WHERE c.id=r.campaign_id AND c.status='finished' RETURNING c.id
 )
 UPDATE email_sequence_enrollments e SET
  state=CASE WHEN f.id IS NULL THEN 'stopped' WHEN n.position IS NULL THEN 'completed' ELSE 'waiting' END,
  reason=CASE WHEN f.id IS NULL THEN 'campaign cancelled or deleted' ELSE '' END,
  position=coalesce(n.position,r.position),
  due_at=coalesce(e.enrolled_at+make_interval(mins=>n.delay_minutes),e.due_at)
 FROM ended r LEFT JOIN finished f ON f.id=r.campaign_id
 LEFT JOIN email_sequence_steps n ON n.sequence_id=r.sequence_id AND n.position=r.position+1
 WHERE e.sequence_id=r.sequence_id AND e.position=r.position AND e.state='running'`); err != nil {
		return err
	}

	// Opting out of an earlier step also prevents subsequent list additions.
	if _, err = tx.ExecContext(ctx, `
 UPDATE email_sequence_enrollments e SET state='stopped',reason='subscriber unavailable or unsubscribed'
 FROM subscribers s WHERE s.id=e.subscriber_id AND e.state='waiting' AND e.due_at<=now() AND (
  s.status<>'enabled' OR EXISTS (
    SELECT 1 FROM email_sequence_steps st JOIN subscriber_lists sl ON sl.list_id=st.list_id
    WHERE st.sequence_id=e.sequence_id AND st.position<=e.position AND sl.subscriber_id=e.subscriber_id
    AND sl.status='unsubscribed'))`); err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
 UPDATE email_sequence_enrollments e SET state='stopped',reason='campaign or list changed'
 FROM email_sequence_steps st LEFT JOIN campaigns c ON c.id=st.campaign_id
 LEFT JOIN lists l ON l.id=st.list_id
 WHERE e.sequence_id=st.sequence_id AND e.position=st.position AND e.state='waiting' AND e.due_at<=now()
 AND (c.id IS NULL OR l.id IS NULL OR c.type<>'regular' OR c.status='cancelled'
 OR NOT (c.messenger='email' OR c.messenger LIKE 'email-%')
 OR NOT EXISTS(SELECT 1 FROM campaign_lists cl WHERE cl.campaign_id=c.id AND cl.list_id=l.id)
 OR EXISTS(SELECT 1 FROM campaign_lists cl WHERE cl.campaign_id=c.id AND cl.list_id<>l.id))`); err != nil {
		return err
	}

	var due []batch
	if err = tx.SelectContext(ctx, &due, `
 SELECT q.id AS sequence_id,st.position,st.campaign_id,st.list_id
 FROM email_sequence_steps st JOIN email_sequences q ON q.id=st.sequence_id
 JOIN campaigns c ON c.id=st.campaign_id JOIN lists l ON l.id=st.list_id
 CROSS JOIN LATERAL (SELECT (now() AT TIME ZONE q.timezone)::time AS local_time) clock
 WHERE q.enabled AND c.status IN ('draft','finished') AND l.status='active'
 AND EXISTS(SELECT 1 FROM email_sequence_enrollments e WHERE e.sequence_id=q.id AND e.position=st.position
            AND e.state='waiting' AND e.due_at<=now())
 AND (st.window_start IS NULL OR CASE WHEN st.window_start<st.window_end
      THEN local_time>=st.window_start AND local_time<st.window_end
      ELSE local_time>=st.window_start OR local_time<st.window_end END)
 ORDER BY c.id,q.id FOR UPDATE OF q,c,l SKIP LOCKED`); err != nil {
		return err
	}
	for _, b := range due {
		if err := b.start(ctx, tx); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type batch struct {
	Sequence int `db:"sequence_id"`
	Position int
	Campaign int `db:"campaign_id"`
	List     int `db:"list_id"`
}

func (b batch) start(ctx context.Context, tx *sqlx.Tx) error {
	// Multiple sequences can reference the same campaign. Never extend the
	// audience of an in-flight batch or change its cursor.
	var ready bool
	if err := tx.GetContext(ctx, &ready, `SELECT EXISTS(SELECT 1 FROM campaigns c
 JOIN campaign_lists cl ON cl.campaign_id=c.id AND cl.list_id=$2
 WHERE c.id=$1 AND c.status IN ('draft','finished') AND c.type='regular'
 AND (c.messenger='email' OR c.messenger LIKE 'email-%')
 AND NOT EXISTS(SELECT 1 FROM campaign_lists WHERE campaign_id=c.id AND list_id<>$2)
 AND NOT EXISTS(SELECT 1 FROM email_sequence_runs WHERE campaign_id=c.id))`, b.Campaign, b.List); err != nil || !ready {
		return err
	}

	// Keep all existing opt-in and unsubscribe states. An unconfirmed member
	// of a double opt-in list waits for confirmation through listmonk.
	if _, err := tx.ExecContext(ctx, `
 INSERT INTO subscriber_lists (subscriber_id,list_id)
 SELECT e.subscriber_id,$3 FROM email_sequence_enrollments e JOIN subscribers s ON s.id=e.subscriber_id
 WHERE e.sequence_id=$1 AND e.position=$2 AND e.state='waiting' AND e.due_at<=now() AND s.status='enabled'
 ORDER BY e.subscriber_id FOR UPDATE OF e ON CONFLICT DO NOTHING`, b.Sequence, b.Position, b.List); err != nil {
		return err
	}

	_, err := tx.ExecContext(ctx, `
 WITH picked AS (
  UPDATE email_sequence_enrollments e SET state='running'
  FROM subscriber_lists sl JOIN lists l ON l.id=sl.list_id JOIN subscribers s ON s.id=sl.subscriber_id
  WHERE e.sequence_id=$1 AND e.position=$2 AND e.state='waiting' AND e.due_at<=now()
  AND e.subscriber_id=s.id AND s.status='enabled' AND l.id=$3 AND sl.status<>'unsubscribed'
  AND (l.optin='single' OR sl.status='confirmed') RETURNING e.subscriber_id
 ), run AS (
  INSERT INTO email_sequence_runs(campaign_id,sequence_id,position)
  SELECT id,$1,$2 FROM campaigns WHERE id=$4 AND EXISTS(SELECT 1 FROM picked)
  RETURNING campaign_id
 )
 UPDATE campaigns SET status='running',updated_at=now()
 WHERE id IN (SELECT campaign_id FROM run)`, b.Sequence, b.Position, b.List, b.Campaign)
	return err
}
