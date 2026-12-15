-- Module-owned tables. Existing listmonk installations need no version bump.
CREATE TABLE IF NOT EXISTS email_sequences (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    timezone TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT true
);

CREATE TABLE IF NOT EXISTS email_sequence_steps (
    sequence_id INTEGER NOT NULL REFERENCES email_sequences ON DELETE CASCADE,
    position INTEGER NOT NULL,
    campaign_id INTEGER REFERENCES campaigns ON DELETE SET NULL,
    list_id INTEGER REFERENCES lists ON DELETE SET NULL,
    delay_minutes INTEGER NOT NULL CHECK (delay_minutes >= 0),
    window_start TIME,
    window_end TIME,
    PRIMARY KEY (sequence_id, position),
    UNIQUE (sequence_id, campaign_id),
    UNIQUE (sequence_id, list_id)
);

CREATE TABLE IF NOT EXISTS email_sequence_enrollments (
    sequence_id INTEGER NOT NULL REFERENCES email_sequences ON DELETE CASCADE,
    subscriber_id INTEGER NOT NULL REFERENCES subscribers ON DELETE CASCADE,
    enrolled_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    position INTEGER NOT NULL DEFAULT 1,
    due_at TIMESTAMPTZ NOT NULL,
    state TEXT NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting','running','completed','stopped')),
    reason TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (sequence_id, subscriber_id)
);
CREATE INDEX IF NOT EXISTS email_sequence_due ON email_sequence_enrollments
    (sequence_id, position, state, due_at);

CREATE INDEX IF NOT EXISTS email_sequence_recent ON email_sequence_enrollments (sequence_id, enrolled_at DESC);
CREATE INDEX IF NOT EXISTS email_sequence_pending ON email_sequence_enrollments (due_at) WHERE state='waiting';

-- A durable fence independent of membership. Even if every recipient is deleted
-- during a send, the manager must never fall back to the full list.
CREATE TABLE IF NOT EXISTS email_sequence_runs (
    campaign_id INTEGER PRIMARY KEY,
    sequence_id INTEGER NOT NULL REFERENCES email_sequences,
    position INTEGER NOT NULL,
    previous_cursor INTEGER,
    UNIQUE (sequence_id, position)
);
