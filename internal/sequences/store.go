package sequences

import (
	"github.com/knadh/listmonk/internal/manager"
	"github.com/knadh/listmonk/models"
	"github.com/lib/pq"
)

// Store scopes a sequence launch to the current enrollment batch. Campaign rendering, delivery,
// checkpoints, error handling and status transitions stay in the native manager.
type Store struct {
	manager.Store
	Sequences *Service
}

// NextCampaigns resets the cursor exactly once, when the native manager
// actually picks up the batch. Until then an earlier send can still flush
// its final checkpoint. Resuming a paused batch must keep its own checkpoint.
func (s Store) NextCampaigns(current, counts, last []int64) ([]*models.Campaign, error) {
	campaigns, err := s.Store.NextCampaigns(current, counts, last)
	if err != nil || len(campaigns) == 0 {
		return campaigns, err
	}
	ids := make([]int, 0, len(campaigns))
	byID := make(map[int]*models.Campaign, len(campaigns))
	for _, c := range campaigns {
		ids = append(ids, c.ID)
		byID[c.ID] = c
	}

	var started []int
	if err := s.Sequences.db.Select(&started, `
 WITH first_pickup AS (
   UPDATE email_sequence_runs r SET previous_cursor=c.last_subscriber_id
   FROM campaigns c WHERE c.id=r.campaign_id AND c.id=ANY($1::int[])
   AND r.previous_cursor IS NULL AND c.status='running'
   RETURNING c.id
 )
 UPDATE campaigns SET last_subscriber_id=0
 WHERE id IN (SELECT id FROM first_pickup) RETURNING id`, pq.Array(ids)); err != nil {
		return nil, err
	}
	for _, id := range started {
		byID[id].LastSubscriberID = 0
	}
	return campaigns, nil
}

func (s Store) NextSubscribers(campaign, after, limit int) ([]models.Subscriber, error) {
	var active bool
	if err := s.Sequences.db.Get(&active, "SELECT EXISTS(SELECT 1 FROM email_sequence_runs WHERE campaign_id=$1)", campaign); err != nil {
		return nil, err
	}
	if !active {
		return s.Store.NextSubscribers(campaign, after, limit)
	}

	var out []models.Subscriber
	err := s.Sequences.db.Select(&out, `
 SELECT s.* FROM email_sequence_runs r
 JOIN campaigns c ON c.id=r.campaign_id AND c.status='running'
 JOIN email_sequence_steps st ON st.sequence_id=r.sequence_id AND st.position=r.position
 JOIN campaign_lists cl ON cl.campaign_id=c.id AND cl.list_id=st.list_id
 JOIN lists l ON l.id=cl.list_id AND l.status='active'
 JOIN email_sequence_enrollments e ON e.sequence_id=r.sequence_id AND e.position=r.position AND e.state='running'
 JOIN subscribers s ON s.id=e.subscriber_id AND s.status='enabled'
 JOIN subscriber_lists sl ON sl.list_id=l.id AND sl.subscriber_id=s.id
 WHERE r.campaign_id=$1 AND s.id>$2 AND sl.status<>'unsubscribed'
 AND (l.optin='single' OR sl.status='confirmed')
 AND NOT EXISTS (
   SELECT 1 FROM email_sequence_steps prev
   JOIN subscriber_lists opted_out ON opted_out.list_id=prev.list_id AND opted_out.subscriber_id=s.id
   WHERE prev.sequence_id=r.sequence_id AND prev.position<r.position AND opted_out.status='unsubscribed'
 )
 ORDER BY s.id LIMIT $3`, campaign, after, limit)
	return out, err
}
