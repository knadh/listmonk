# Email Sequences

Open **Campaigns → Email Sequences** at `/admin/sequences`. Create each regular email campaign in listmonk first, with one active list per campaign. Choose a different list for every step in a sequence. Draft, running and finished campaigns are eligible. The builder stores the campaign and list IDs and uses the current campaign content at send time.

## Enrollment

Give a trusted integration the `sequences:enroll` user permission. It can enroll an existing enabled subscriber in any sequence. The global `sequences:manage` permission includes enrollment, access to recipient emails and the ability to launch any eligible campaign. Reserve it for operators with that level of access.

Use the native listmonk API token and exactly one of `subscriber_id` or `email`.

```sh
curl -X POST "$LISTMONK_URL/api/sequences/1/enroll" \
  -H "Authorization: token $LISTMONK_USER:$LISTMONK_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"subscriber_id":123}'
```

The alternative request body is `{"email":"person@example.org"}`. Email matching is case-insensitive. Success returns HTTP 200 with the enrollment in `data`. Inspect `state`, `position` (starting at 1), `enrolled_at` and `due_at`. Retrying returns the existing enrollment, including completed or stopped enrollments. This keeps the original schedule and prevents duplicate sends. Missing subscribers or sequences return 404, disabled or blocklisted subscribers return 409, and invalid input returns 400.

## Builder API

Create a sequence with `POST /api/sequences`. New sequences are enabled. List IDs are resolved from each campaign. Supplying `list_id` also verifies the expected association.

```json
{
  "name": "Welcome",
  "timezone": "Europe/Moscow",
  "steps": [
    {"campaign_id": 1, "delay_minutes": 0},
    {"campaign_id": 2, "delay_minutes": 1440, "window_start": "09:00", "window_end": "18:00"}
  ]
}
```

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/sequences/campaigns` | Eligible campaigns, lists and opt-in modes |
| GET | `/api/sequences` or `/api/sequences/:id` | Steps and enrollment totals by state |
| PUT | `/api/sequences/:id` | Replace the name, time zone and steps of an idle sequence |
| PUT | `/api/sequences/:id/status` | Pause with `{"enabled":false}` or resume with `{"enabled":true}` |
| GET | `/api/sequences/:id/enrollments` | Last 100 enrollments, optionally filtered by exact `?email=` |
| DELETE | `/api/sequences/:id/enrollments/:subscriber_id` | Stop a waiting enrollment and retain its history |
| DELETE | `/api/sequences/:id` | Delete an idle sequence and its history, keeping campaigns and lists |

## Scheduling and delivery

- Delays are nondecreasing minutes since enrollment. Steps run in order. If a previous campaign runs late, the next step can be due immediately after it finishes.
- The scheduler checks every five seconds. Each optional daily launch window includes its start and excludes its end. Overnight windows such as 22:00–06:00 work. The time zone defaults to UTC in the API. A window controls when a batch can start. Native queues, rate limits and delivery can extend beyond the window.
- Pausing prevents new launches. Enrollment remains available and elapsed time continues to count. Running batches finish normally. Finish or stop outstanding enrollments before editing steps or deleting a sequence.
- At launch the scheduler adds due subscribers to the selected list, preserving existing membership and consent. Unsubscribing from the current or a previous step stops further steps. Double opt-in lists require confirmation through listmonk. The module leaves new memberships unconfirmed and sends no confirmation request itself.
- A draft or finished campaign becomes `running`. If it is already busy, new recipients wait for a separate batch. A store wrapper selects only the batch's enrolled subscribers and preserves the native resume checkpoint. A manual launch from the Campaigns page still uses normal listmonk addressing. Use dedicated campaigns and lists for sequences.
- The manager renders and sends messages, tracks campaign statistics and handles errors. The campaign's native counts reflect its list and cumulative sends. Use the sequence page for enrollment counts. The scheduler advances a step when the campaign reaches `finished`. This status does not guarantee SMTP acceptance or delivery to every mailbox.

## Deployment

At startup the module creates its four PostgreSQL tables and indexes using [schema.sql](schema.sql). The database user needs permission to create them. Existing installations retain the upstream schema version. No separate scheduler service is required.

Run one active campaign manager and start additional web replicas with `--passive`. **Deploy this build to all active workers before enabling sequences.** An older worker can interpret a running sequence campaign as a send to the entire list. Before rollback, pause all sequences, finish or cancel their running campaigns and wait until `SELECT count(*) FROM email_sequence_runs` returns zero.

Run the PostgreSQL tests with a database that permits temporary tables. Each test uses a session-local schema.

```sh
SEQUENCE_TEST_DSN='host=localhost dbname=listmonk_test sslmode=disable' go test -count=1 ./internal/sequences
```
