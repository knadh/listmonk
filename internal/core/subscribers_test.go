package core

import (
	"log"
	"net/http"
	"os"
	"slices"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/goyesql/v2"
	"github.com/knadh/listmonk/internal/i18n"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v5"
)

func TestQuerySubscribers(t *testing.T) {
	dsn := os.Getenv("LISTMONK_TEST_DB")
	if dsn == "" {
		t.Skip("set LISTMONK_TEST_DB to run PostgreSQL integration tests")
	}

	db := sqlx.MustConnect("postgres", dsn)
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.MustExec(`
		CREATE TYPE pg_temp.subscriber_status AS ENUM ('enabled', 'disabled');
		CREATE TYPE pg_temp.subscription_status AS ENUM ('confirmed', 'unconfirmed');
		CREATE TEMP TABLE subscribers (id INT PRIMARY KEY, name TEXT, email TEXT, status pg_temp.subscriber_status);
		CREATE TEMP TABLE lists (id INT PRIMARY KEY);
		CREATE TEMP TABLE subscriber_lists (subscriber_id INT, list_id INT, status pg_temp.subscription_status,
			created_at TIMESTAMPTZ, updated_at TIMESTAMPTZ, meta JSONB, PRIMARY KEY (subscriber_id, list_id));
		CREATE TEMP TABLE mat_list_subscriber_stats (list_id INT, status pg_temp.subscription_status, subscriber_count INT);
		INSERT INTO subscribers VALUES (1,'A','a@test','enabled'), (2,'B','b@test','disabled'), (3,'B','c@test','enabled');
		INSERT INTO lists VALUES (1), (2);
		INSERT INTO subscriber_lists VALUES (1,1,'confirmed'), (1,2,'confirmed'), (2,1,'unconfirmed');
		INSERT INTO mat_list_subscriber_stats VALUES (0,NULL,30), (1,'confirmed',10), (1,'unconfirmed',0), (2,'confirmed',5);
	`)

	q := goyesql.MustParseFile("../../queries/subscribers.sql")
	prepare := func(name string) *sqlx.Stmt {
		stmt, err := db.Preparex(q[name].Query)
		if err != nil {
			t.Fatal(err)
		}
		return stmt
	}
	c := &Core{db: db, log: log.Default(), i18n: &i18n.I18n{}, q: &models.Queries{
		QuerySubscribers:                 q["query-subscribers"].Query,
		QuerySubscribersIDs:              q["query-subscribers-ids"].Query,
		QuerySubscribersListIDs:          q["query-subscribers-list-ids"].Query,
		QuerySubscribersMembershipIDs:    q["query-subscribers-membership-ids"].Query,
		QuerySubscribersMembershipFilter: q["query-subscribers-membership-filter"].Query,
		QuerySubscribersCustomIDs:        q["query-subscribers-custom-ids"].Query,
		QuerySubscribersCount:            q["query-subscribers-count"].Query,
		QuerySubscribersCountAll:         prepare("query-subscribers-count-all"),
		GetSubscriberListsLazy:           prepare("get-subscriber-lists-lazy"),
	}}

	check := func(lists []int, search, expr, subStatus, status, sort string, offset, limit, wantTotal int, ids ...int) {
		t.Helper()
		rows, total, err := c.QuerySubscribers(search, expr, lists, subStatus, status, "asc", sort, offset, limit)
		if err != nil || total != wantTotal || !slices.Equal(rows.GetIDs(), ids) {
			t.Errorf("got %v, total %d, err %v, want %v, total %d", rows.GetIDs(), total, err, ids, wantTotal)
		}
	}
	check(nil, "", "", "", "", "", 1, 1, 3, 2)
	c.consts.CacheSlowQueries = true
	check(nil, "", "", "", "", "", 1, 1, 30, 2)
	check([]int{1}, "", "", "confirmed", "", "", 0, 1, 10, 1)
	check([]int{1}, "", "", "unconfirmed", "", "", 0, 1, 1, 2)
	check([]int{1, 2}, "", "", "", "", "", 0, 0, 2, 1, 2)
	check([]int{1, 2}, "", "", "", "", "", 0, 1, 2, 1)
	check([]int{1, 1}, "", "", "", "", "", 1, 1, 2, 2)
	check([]int{1, 2}, "", "subscribers.email LIKE '%@test'", "", "", "name", 1, 1, 2, 2)
	check(nil, "", "", "confirmed", "", "", 0, 1, 1, 1)
	check(nil, "", "", "none", "", "", 0, 1, 1, 3)
	check(nil, "B", "", "", "", "name", 1, 1, 2, 3)
	check(nil, "", "", "", "enabled", "", 0, 0, 2, 1, 3)
	check(nil, "", "", "", "enabled", "", 0, 1, 2, 1)
	check([]int{1}, "B", "", "", "", "", 0, 1, 1, 2)
	check(nil, "@test", "", "confirmed", "", "", 0, 1, 1, 1)
	check([]int{2}, "@test", "", "", "", "", 0, 1, 1, 1)
	check([]int{1, 2}, "@test", "", "", "", "", 0, 1, 2, 1)
	check([]int{1}, "", "subscribers.id = 2", "", "", "", 0, 1, 1, 2)
	check([]int{1, 2}, "", "subscriber_lists.list_id = 2", "", "", "status", 0, 1, 1, 1)
	check([]int{1}, "", "", "none", "", "", 0, 1, 0)
	check([]int{0}, "", "", "", "", "", 0, 1, 0)
	check([]int{-1}, "", "", "", "", "", 0, 1, 0)

	// Descending ties use descending IDs, with memberships loaded in page order.
	rows, total, err := c.QuerySubscribers("", "", nil, "", "", "desc", "name", 0, 2)
	if err != nil || total != 30 || !slices.Equal(rows.GetIDs(), []int{3, 2}) {
		t.Fatalf("descending page: got %v, total %d, err %v", rows.GetIDs(), total, err)
	}
	if lists := rows[1].ParsedLists(); len(rows[0].ParsedLists()) != 0 || len(lists) != 1 || lists[0].ID != 1 {
		t.Errorf("unexpected memberships: %s, %s", rows[0].Lists, rows[1].Lists)
	}

	// Stale positive counts must not contradict the page or hide a new page.
	check(nil, "", "", "", "", "", 0, 0, 3, 1, 2, 3)
	check(nil, "", "", "", "", "", 2, 2, 3, 3)
	check(nil, "", "", "", "", "", 4, 2, 3)
	db.MustExec("UPDATE mat_list_subscriber_stats SET subscriber_count = 1 WHERE list_id = 0")
	check(nil, "", "", "", "", "", 0, 1, 3, 1)
	check(nil, "", "", "", "", "", 1, 1, 3, 2)
	db.MustExec("DELETE FROM subscriber_lists WHERE list_id = 2")
	check([]int{2}, "", "", "", "", "", 0, 1, 0)

	for _, tc := range []struct {
		lists             []int
		subStatus, status string
	}{
		{nil, "", "invalid"},
		{nil, "invalid", ""},
		{[]int{1}, "invalid", ""},
	} {
		_, _, err := c.QuerySubscribers("", "", tc.lists, tc.subStatus, tc.status, "", "", 0, 1)
		if echo.StatusCode(err) != http.StatusBadRequest {
			t.Errorf("invalid filters %+v: expected HTTP 400, got %v", tc, err)
		}
	}
	if _, _, err := c.QuerySubscribers("", "EXISTS (SELECT 1 FROM mat_list_subscriber_stats)", nil, "", "", "", "", 0, 1); err == nil {
		t.Fatal("expected a query on a restricted table to fail")
	}
}
