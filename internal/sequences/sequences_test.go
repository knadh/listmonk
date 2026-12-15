package sequences

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/listmonk/internal/manager"
	"github.com/knadh/listmonk/models"
	_ "github.com/lib/pq"
)

func TestValidate(t *testing.T) {
	first := Step{CampaignID: 1, Delay: 30}
	for _, bad := range []Step{{CampaignID: 1, Delay: 60}, {CampaignID: 2, Delay: 5}, {CampaignID: 2, Delay: 45, Start: "09:00"}, {CampaignID: 2, Delay: 50, Start: "28:00", End: "12:00"}} {
		if validate(Sequence{Name: "test", Steps: []Step{first, bad}}) == nil {
			t.Errorf("accepted invalid step: %+v", bad)
		}
	}
	if err := validate(Sequence{Name: "test", Steps: []Step{first, {CampaignID: 2, Delay: 60, Start: "22:00", End: "05:00"}}}); err != nil {
		t.Fatal(err)
	}
}

// The search path is limited to this session's temporary schema. No listmonk
// data or tables are used, including when a developer provides a populated DB.
func testService(t *testing.T) *Service {
	t.Helper()
	dsn := os.Getenv("SEQUENCE_TEST_DSN")
	if dsn == "" {
		t.Skip("set SEQUENCE_TEST_DSN to run PostgreSQL integration tests")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	db.MustExec(`SET search_path TO pg_temp;
 SET TIME ZONE 'UTC';
 CREATE TEMP TABLE subscribers(id int primary key,email text,status text default 'enabled');
 CREATE TEMP TABLE lists(id int primary key,name text,optin text default 'single',status text default 'active');
 CREATE TEMP TABLE campaigns(id int primary key,name text,type text default 'regular',messenger text default 'email',
 status text default 'draft',last_subscriber_id int default 0,updated_at timestamptz);
 CREATE TEMP TABLE campaign_lists(campaign_id int,list_id int);
 CREATE TEMP TABLE subscriber_lists(subscriber_id int,list_id int,status text default 'unconfirmed',primary key(subscriber_id,list_id));
 INSERT INTO subscribers(id,email) VALUES(1,'first@example.org'),(2,'second@example.org'),(3,'other@example.org');
 INSERT INTO lists(id,name) VALUES(1,'one'),(2,'two');
 INSERT INTO campaigns(id,name) VALUES(1,'welcome'),(2,'follow up'),(3,'same list');
 INSERT INTO campaign_lists VALUES(1,1),(2,2),(3,1);
 INSERT INTO subscriber_lists VALUES(3,1,'confirmed');`)
	s, err := New(db)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDispatch(t *testing.T) {
	ctx := context.Background()
	s := testService(t)
	q := Sequence{Name: "Test", Steps: []Step{{CampaignID: 1}, {CampaignID: 2, Delay: 60}}}
	id, err := s.Save(ctx, 0, q)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Save(ctx, 0, Sequence{Name: "bad", Steps: []Step{{CampaignID: 1}, {CampaignID: 3}}}); !errors.Is(err, ErrInvalid) {
		t.Fatal("shared list accepted", err)
	}
	e, err := s.Enroll(ctx, id, 2, "")
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.Enroll(ctx, id, 0, "SECOND@example.org")
	if err != nil || !again.EnrolledAt.Equal(e.EnrolledAt) {
		t.Fatal("duplicate enrollment", err)
	}
	if err = s.Delete(ctx, id); !errors.Is(err, ErrBusy) {
		t.Fatal("removed live sequence", err)
	}
	store := Store{Sequences: s}
	tick := func() {
		t.Helper()
		if err := s.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	check := func(camp, sub int) {
		t.Helper()
		rows, err := store.NextSubscribers(camp, 0, 20)
		if err != nil || len(rows) != 1 || rows[0].ID != sub {
			t.Fatalf("campaign %d audience: %v, %v", camp, rows, err)
		}
		rows, err = store.NextSubscribers(camp, sub, 20)
		if err != nil || len(rows) != 0 {
			t.Fatal("cursor ignored", err)
		}
	}
	tick()
	check(1, 2)
	// Lower ID arrives during a running batch. The next launch must exclude
	// both the previous subscriber and unrelated members of the same list.
	if _, err = s.Enroll(ctx, id, 1, ""); err != nil {
		t.Fatal(err)
	}
	tick()
	check(1, 2)
	s.db.MustExec("UPDATE campaigns SET status='finished',last_subscriber_id=2 WHERE id=1")
	tick()
	check(1, 1)
	rows, err := s.Enrollments(ctx, id, "second@example.org")
	if err != nil || len(rows) != 1 || rows[0].Position != 2 || rows[0].DueAt.Sub(e.EnrolledAt).Minutes() != 60 {
		t.Fatal("wrong follow up", err, rows)
	}
	s.db.MustExec("UPDATE campaigns SET status='finished',last_subscriber_id=1 WHERE id=1")
	tick()
	s.db.MustExec("UPDATE subscriber_lists SET status='unsubscribed' WHERE subscriber_id=2")
	s.db.MustExec("UPDATE email_sequence_enrollments SET due_at=now()")
	if err = s.Enable(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	tick()
	seq, err := s.List(ctx, id)
	if err != nil || seq[0].Running != 0 || seq[0].Stopped != 1 || seq[0].Waiting != 1 {
		t.Fatal("pause or opt-out failed", seq, err)
	}
	if err = s.Enable(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	tick()
	check(2, 1)
	s.db.MustExec("UPDATE campaigns SET status='finished' WHERE id=2")
	tick()
	again, err = s.Enroll(ctx, id, 1, "")
	if err != nil || again.State != "completed" {
		t.Fatal("duplicate restarted sequence", again, err)
	}
}

func TestConsentAndWindow(t *testing.T) {
	ctx := context.Background()
	s := testService(t)
	s.db.MustExec("UPDATE lists SET optin='double'")
	id, err := s.Save(ctx, 0, Sequence{Name: "test", Steps: []Step{{CampaignID: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Enroll(ctx, id, 1, ""); err != nil {
		t.Fatal(err)
	}
	s.db.MustExec("UPDATE email_sequence_steps SET window_start=(now()+interval '1 hour')::time,window_end=(now()+interval '2 hours')::time")
	if err = s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = s.db.Get(&count, "SELECT count(*) FROM subscriber_lists WHERE subscriber_id=1"); err != nil || count != 0 {
		t.Fatal("outside window", count, err)
	}
	s.db.MustExec("UPDATE email_sequence_steps SET window_start=(now()-interval '1 hour')::time,window_end=(now()+interval '1 hour')::time")
	if err = s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.db.Get(&count, "SELECT count(*) FROM email_sequence_runs"); err != nil || count != 0 {
		t.Fatal("unconfirmed member selected", err)
	}
	s.db.MustExec("UPDATE subscriber_lists SET status='confirmed' WHERE subscriber_id=1")
	if err = s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	store := Store{Sequences: s}
	got, err := store.NextSubscribers(1, 0, 10)
	if err != nil || len(got) != 1 || got[0].ID != 1 {
		t.Fatal("confirmed member missing", got, err)
	}
	s.db.MustExec("DELETE FROM subscribers WHERE id=1")
	got, err = store.NextSubscribers(1, 0, 10)
	if err != nil || len(got) != 0 {
		t.Fatal("unexpected fallback to full list", got, err)
	}
}

type nativeStore struct {
	manager.Store
	campaigns []*models.Campaign
}

func (n nativeStore) NextCampaigns(_, _, _ []int64) ([]*models.Campaign, error) {
	return n.campaigns, nil
}
func (n nativeStore) NextSubscribers(campaign, after, limit int) ([]models.Subscriber, error) {
	return []models.Subscriber{{Email: "native@example.org"}}, nil
}

func TestPickupAndResume(t *testing.T) {
	ctx := context.Background()
	s := testService(t)
	id, err := s.Save(ctx, 0, Sequence{Name: "test", Steps: []Step{{CampaignID: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Enroll(ctx, id, 1, ""); err != nil {
		t.Fatal(err)
	}
	s.db.MustExec("UPDATE campaigns SET last_subscriber_id=100, status='finished'")
	if err = s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	native := nativeStore{campaigns: []*models.Campaign{{}, {}}}
	for i, c := range native.campaigns {
		c.ID = i + 1
		c.LastSubscriberID = 100
	}
	store := Store{Store: native, Sequences: s}
	picked, err := store.NextCampaigns(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if picked[0].LastSubscriberID != 0 || picked[1].LastSubscriberID != 100 {
		t.Fatal("cursor reset on wrong campaign")
	}
	rows, err := store.NextSubscribers(2, 0, 10)
	if err != nil || len(rows) != 1 || rows[0].Email != "native@example.org" {
		t.Fatal("native campaign changed", err)
	}
	s.db.MustExec("UPDATE campaigns SET last_subscriber_id=1 WHERE id=1")
	native.campaigns[0].LastSubscriberID = 1
	picked, err = store.NextCampaigns(nil, nil, nil)
	if err != nil || picked[0].LastSubscriberID != 1 {
		t.Fatal("checkpoint lost on resume", err)
	}
	s.db.MustExec("UPDATE campaigns SET status='finished' WHERE id=1")
	if err = s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	var checkpoint int
	if err = s.db.Get(&checkpoint, "SELECT last_subscriber_id FROM campaigns WHERE id=1"); err != nil || checkpoint != 100 {
		t.Fatal("checkpoint not restored", checkpoint, err)
	}
}

func TestBatchAndLateOptOut(t *testing.T) {
	ctx := context.Background()
	s := testService(t)
	store := Store{Sequences: s}
	id, err := s.Save(ctx, 0, Sequence{Name: "Batch", Steps: []Step{{CampaignID: 1}, {CampaignID: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range []int{1, 2} {
		if _, err := s.Enroll(ctx, id, sub, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := store.NextSubscribers(1, 0, 10)
	if err != nil || len(got) != 2 || got[0].ID != 1 || got[1].ID != 2 {
		t.Fatal("wrong batch", got, err)
	}

	s.db.MustExec("UPDATE campaigns SET status='finished' WHERE id=1")
	if err := s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	// The recipient used the first email's unsubscribe link after the
	// scheduler launched the follow-up, before the manager fetched it.
	s.db.MustExec("UPDATE subscriber_lists SET status='unsubscribed' WHERE list_id=1 AND subscriber_id=1")
	got, err = store.NextSubscribers(2, 0, 10)
	if err != nil || len(got) != 1 || got[0].ID != 2 {
		t.Fatal("late opt-out ignored", got, err)
	}
	s.db.MustExec("UPDATE campaigns SET status='cancelled' WHERE id=2")
	if err := s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := s.List(ctx, id)
	if err != nil || len(rows) != 1 || rows[0].Stopped != 2 {
		t.Fatal("cancelled batch did not stop", rows, err)
	}
}
