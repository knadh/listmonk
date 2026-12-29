package migrations

import (
	"log"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V7_0_0(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf, lo *log.Logger) error {
	lo.Println("IMPORTANT: this upgrade might take a while if you have a large database. Please be patient ...")

	// Preserve users when their list role is deleted.
	if _, err := db.Exec(`
        ALTER TABLE users
            DROP CONSTRAINT IF EXISTS users_list_role_id_fkey,
            ADD CONSTRAINT users_list_role_id_fkey
                FOREIGN KEY (list_role_id) REFERENCES roles(id) ON DELETE SET NULL;
	`); err != nil {
		return err
	}

	// Settings.
	if _, err := db.Exec(`
        -- Migrate existing from_email to from_email[].
        UPDATE settings SET value = JSONB_BUILD_ARRAY(value)
        WHERE key = 'app.from_email' AND JSONB_TYPEOF(value) = 'string';

        -- Migrate SES settings to an object.
        INSERT INTO settings (key, value)
        SELECT 'bounce.ses', JSONB_BUILD_OBJECT(
            'enabled', COALESCE((SELECT (value#>>'{}')::BOOLEAN FROM settings WHERE key = 'bounce.ses_enabled'), false),
            'topic_arns', '[]'::JSONB
        )
        ON CONFLICT (key) DO NOTHING;

        DELETE FROM settings WHERE key = 'bounce.ses_enabled';

        -- Migrate SendGrid settings to an object.
        INSERT INTO settings (key, value)
        SELECT 'bounce.sendgrid', JSONB_BUILD_OBJECT(
            'enabled', COALESCE((SELECT (value#>>'{}')::BOOLEAN FROM settings WHERE key = 'bounce.sendgrid_enabled'), false),
            'key', COALESCE((SELECT value#>>'{}' FROM settings WHERE key = 'bounce.sendgrid_key'), '')
        )
        ON CONFLICT (key) DO NOTHING;

        DELETE FROM settings WHERE key IN ('bounce.sendgrid_enabled', 'bounce.sendgrid_key');

        -- Consolidate upload settings from many individualkeys into maps.
        INSERT INTO settings (key, value)
        SELECT 'upload.filesystem', '{"upload_path": "uploads", "upload_uri": "/uploads"}'::JSONB ||
            COALESCE(JSONB_OBJECT_AGG(SUBSTR(key, 19), value), '{}'::JSONB)
        FROM settings WHERE key LIKE 'upload.filesystem.%'
        ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value || settings.value;

        DELETE FROM settings WHERE key LIKE 'upload.filesystem.%';

        INSERT INTO settings (key, value)
        SELECT 'upload.s3', '{"url": "https://ap-south-1.s3.amazonaws.com", "public_url": "", "aws_access_key_id": "", "aws_secret_access_key": "", "aws_default_region": "ap-south-1", "bucket": "", "bucket_domain": "", "bucket_path": "/", "bucket_type": "public", "expiry": "167h"}'::JSONB ||
            COALESCE(JSONB_OBJECT_AGG(SUBSTR(key, 11), value), '{}'::JSONB)
        FROM settings WHERE key LIKE 'upload.s3.%'
        ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value || settings.value;

        DELETE FROM settings WHERE key LIKE 'upload.s3.%';

        -- Maximum upload size in KB. Preserve existing values.
        INSERT INTO settings (key, value) VALUES ('upload.max_file_size', '25000')
        ON CONFLICT (key) DO NOTHING;

        -- Login methods.
        INSERT INTO settings (key, value) VALUES
            ('security.enable_passkey_login', 'false'),
            ('security.enable_password_login', 'true'),
            ('security.mandatory_twofa', '{"enabled": false, "user_roles": []}')
        ON CONFLICT (key) DO NOTHING;

        CREATE TABLE IF NOT EXISTS user_passkeys (
            id          SERIAL PRIMARY KEY,
            user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
            name        TEXT NOT NULL,
            credential  JSONB NOT NULL,
            created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
        );
        CREATE UNIQUE INDEX IF NOT EXISTS idx_user_passkeys_credential ON user_passkeys ((credential->>'id'));
        CREATE INDEX IF NOT EXISTS idx_user_passkeys_user_id ON user_passkeys (user_id);

        -- Login session duration.
        INSERT INTO settings (key, value) VALUES ('security.session_duration', '"7d"')
        ON CONFLICT (key) DO NOTHING;

        -- Signed links.
        INSERT INTO settings (key, value) VALUES ('security.signed_links', '{"enabled": false, "ttl": "120d"}')
        ON CONFLICT (key) DO NOTHING;

        -- Internal secret key for signing links.
        INSERT INTO settings (key, value)
        VALUES ('internal.secret_key', TO_JSONB(ENCODE(GEN_RANDOM_BYTES(32), 'hex')))
        ON CONFLICT (key) DO NOTHING;

        -- Add exclude_from_default field to all SMTP servers.
        UPDATE settings
        SET value = (
            SELECT JSONB_AGG(
                JSONB_SET(v, '{exclude_from_default}', COALESCE(v->'exclude_from_default', 'false'::JSONB))
                ORDER BY ord
            )
            FROM JSONB_ARRAY_ELEMENTS(value) WITH ORDINALITY AS t(v, ord)
        )
        WHERE key = 'smtp' AND EXISTS (
            SELECT 1 FROM JSONB_ARRAY_ELEMENTS(value) AS v
            WHERE NOT (v ? 'exclude_from_default')
        );

        -- Preserve the existing OIDC redirect URL.
        UPDATE settings SET value = JSONB_SET(value, '{redirect_url}', (
            SELECT TO_JSONB(RTRIM(value#>>'{}', '/') || '/auth/oidc')
            FROM settings WHERE key = 'app.root_url'
        ))
        WHERE key = 'security.oidc' AND NOT (value ? 'redirect_url');

        -- OIDC RP-initiated logout option.
        UPDATE settings SET value = JSONB_SET(value, '{logout}', 'false'::JSONB)
        WHERE key = 'security.oidc' AND NOT (value ? 'logout');

        -- OIDC e-mail verification.
        UPDATE settings SET value = JSONB_SET(value, '{verify_email}', 'false'::JSONB)
        WHERE key = 'security.oidc' AND NOT (value ? 'verify_email');

        -- OIDC role sync on login.
        UPDATE settings SET value = JSONB_SET(value, '{auto_sync_roles}', 'false'::JSONB)
        WHERE key = 'security.oidc' AND NOT (value ? 'auto_sync_roles');

        -- OIDC claim mapping.
        UPDATE settings SET value = JSONB_SET(value, '{roles}', '[]'::JSONB)
        WHERE key = 'security.oidc' AND NOT (value ? 'roles');

        -- Enable the public subscription API.
        INSERT INTO settings (key, value) VALUES ('app.enable_public_subscription_api', 'false')
        ON CONFLICT (key) DO NOTHING;
	`); err != nil {
		return err
	}

	// User audit log.
	if _, err := db.Exec(`
        CREATE TABLE IF NOT EXISTS user_log (
            id          BIGSERIAL PRIMARY KEY,
            user_id     INTEGER NULL,
            username    TEXT NOT NULL DEFAULT '',
            event       TEXT NOT NULL,
            ip          TEXT NOT NULL DEFAULT '',
            user_agent  TEXT NOT NULL DEFAULT '',
            meta        JSONB NOT NULL DEFAULT '{}',
            created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
        );
        -- Keep historical actor IDs even when the acting account deletes itself.
        ALTER TABLE user_log DROP CONSTRAINT IF EXISTS user_log_user_id_fkey;
        CREATE INDEX IF NOT EXISTS idx_user_log_user_id ON user_log (user_id);
        CREATE INDEX IF NOT EXISTS idx_user_log_event ON user_log (event);
	`); err != nil {
		return err
	}

	// Media tags field.
	if _, err := db.Exec(`
        ALTER TABLE media ADD COLUMN IF NOT EXISTS tags TEXT[] NOT NULL DEFAULT '{}';
        CREATE INDEX IF NOT EXISTS idx_media_tags ON media USING GIN(tags);
	`); err != nil {
		return err
	}

	// List pagination and analytics.
	if _, err := db.Exec(`
CREATE INDEX IF NOT EXISTS idx_sub_lists_list_sub ON subscriber_lists(list_id, subscriber_id);
DROP INDEX IF EXISTS idx_sub_lists_list_id;
CREATE INDEX IF NOT EXISTS idx_sub_lists_created_at ON subscriber_lists(created_at);
CREATE INDEX IF NOT EXISTS idx_sub_lists_unsubscribed_updated_at ON subscriber_lists(updated_at) WHERE status = 'unsubscribed';

DROP MATERIALIZED VIEW IF EXISTS mat_list_charts;
CREATE MATERIALIZED VIEW mat_list_charts AS
    WITH views AS (
        SELECT campaign_id, DATE_TRUNC('week', created_at)::DATE AS date, COUNT(*) AS count
        FROM campaign_views
        WHERE created_at >= CURRENT_DATE - INTERVAL '3 months' AND created_at <= NOW()
        GROUP BY campaign_id, date
    ), counts AS (
        SELECT list_id, DATE_TRUNC('week', created_at)::DATE AS date,
               COUNT(*) AS subscriptions, 0::BIGINT AS unsubscriptions, 0::BIGINT AS campaign_views
        FROM subscriber_lists
        WHERE created_at >= CURRENT_DATE - INTERVAL '3 months' AND created_at <= NOW()
        GROUP BY list_id, date
        UNION ALL
        SELECT list_id, DATE_TRUNC('week', updated_at)::DATE AS date,
               0::BIGINT, COUNT(*), 0::BIGINT
        FROM subscriber_lists
        WHERE status = 'unsubscribed'
            AND updated_at >= CURRENT_DATE - INTERVAL '3 months' AND updated_at <= NOW()
        GROUP BY list_id, date
        UNION ALL
        SELECT cl.list_id, v.date, 0::BIGINT, 0::BIGINT, SUM(v.count)::BIGINT
        FROM views v JOIN campaign_lists cl ON cl.campaign_id = v.campaign_id
        WHERE cl.list_id IS NOT NULL
        GROUP BY cl.list_id, v.date
    )
    SELECT list_id, date, SUM(subscriptions)::BIGINT AS subscriptions,
           SUM(unsubscriptions)::BIGINT AS unsubscriptions,
           SUM(campaign_views)::BIGINT AS campaign_views
    FROM counts
    GROUP BY list_id, date;
CREATE UNIQUE INDEX IF NOT EXISTS mat_list_charts_idx ON mat_list_charts (list_id, date);
	`); err != nil {
		return err
	}

	// trigram indexes for subscriber search.
	for _, q := range []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm`,
		`CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_subs_email_trgm ON subscribers USING GIN (email gin_trgm_ops)`,
		`CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_subs_name_trgm ON subscribers USING GIN (name gin_trgm_ops)`,
	} {
		if _, err := db.Exec(q); err != nil {
			lo.Printf("warning: skipping pg_trgm subscriber indexes: %v", err)
			break
		}
	}

	return nil
}
