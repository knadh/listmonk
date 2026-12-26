-- name: create-user
INSERT INTO users (username, password_login, password, email, name, type, user_role_id, list_role_id, status)
    VALUES($1, $2, (
        CASE
            -- For user types with password_login enabled, bcrypt and store the hash of the password.
            WHEN $6::user_type != 'api' AND $2 AND $3 != ''
                THEN CRYPT($3, GEN_SALT('bf'))
            WHEN $6 = 'api'
            -- For APIs, store the password (token) as-is.
                THEN $3
            ELSE NULL
        END
    ), $4, $5, $6, (SELECT id FROM roles WHERE id = $7 AND type = 'user'), (SELECT id FROM roles WHERE id = $8 AND type = 'list'), $9) RETURNING id;

-- name: update-user
WITH u AS (
    -- Edit is only allowed if there are more than 1 active super users or
    -- if the only superadmin user's status/role isn't being changed.
    SELECT
        CASE
            WHEN (SELECT COUNT(*) FROM users WHERE id != $1 AND status = 'enabled' AND type = 'user' AND user_role_id = 1) = 0  AND ($8 != 1 OR $10 != 'enabled')
            THEN FALSE
            ELSE TRUE
        END AS canEdit
)
UPDATE users SET
    username=(CASE WHEN $2 != '' THEN $2 ELSE username END),
    password_login=$3,
    password=(
        CASE
            WHEN users.type = 'api' AND ($7 = '' OR $7 = 'api') THEN password
            WHEN $3 = TRUE THEN (CASE WHEN $4 != '' THEN CRYPT($4, GEN_SALT('bf')) ELSE password END)
            ELSE NULL
        END
    ),
    email=(CASE WHEN $5 != '' THEN $5 ELSE email END),
    name=(CASE WHEN $6 != '' THEN $6 ELSE name END),
    type=(CASE WHEN $7 != '' THEN $7::user_type ELSE type END),
    user_role_id=(CASE WHEN $8 != 0 THEN (SELECT id FROM roles WHERE id = $8 AND type = 'user') ELSE user_role_id END),
    list_role_id=(
        CASE
            WHEN $9 < 0 THEN NULL
            WHEN $9 > 0 THEN (SELECT id FROM roles WHERE id = $9 AND type = 'list')
            ELSE list_role_id END
    ),
    status=(CASE WHEN $10 != '' THEN $10::user_status ELSE status END),
    updated_at=NOW()
    WHERE id=$1 AND (SELECT canEdit FROM u) = TRUE;

-- name: delete-users
WITH u AS (
    SELECT COUNT(*) AS num FROM users WHERE NOT(id = ANY($1)) AND user_role_id=1 AND type='user' AND status='enabled'
)
DELETE FROM users WHERE id = ANY($1) AND (SELECT num FROM u) > 0 RETURNING id, username, type;

-- name: get-users
WITH ur AS (
    SELECT id, name, permissions FROM roles WHERE type = 'user' AND parent_id IS NULL
),
lr AS (
    SELECT r.id, r.name, r.permissions, r.list_id, l.name AS list_name
    FROM roles r
    LEFT JOIN lists l ON r.list_id = l.id
    WHERE r.type = 'list' AND r.parent_id IS NULL
),
lp AS (
    SELECT lr.id AS list_role_id,
        JSONB_AGG(
            JSONB_BUILD_OBJECT(
                'id', COALESCE(cr.list_id, lr.list_id),
                'name', COALESCE(cl.name, lr.list_name),
                'permissions', COALESCE(cr.permissions, lr.permissions)
            )
        ) AS list_role_perms
    FROM lr
    LEFT JOIN roles cr ON cr.parent_id = lr.id AND cr.type = 'list'
    LEFT JOIN lists cl ON cr.list_id = cl.id
    GROUP BY lr.id
)
SELECT
    users.*,
    ur.id AS user_role_id,
    ur.name AS user_role_name,
    ur.permissions AS user_role_permissions,
    lp.list_role_id,
    lr.name AS list_role_name,
    lp.list_role_perms,
    (SELECT COUNT(*) FROM user_passkeys WHERE user_id = users.id) AS num_passkeys,
    COALESCE(s.num_sessions, 0) AS num_sessions
FROM users
    LEFT JOIN (
        SELECT data->>'user_id' AS user_id, COUNT(*) AS num_sessions
        FROM sessions WHERE created_at >= NOW() - INTERVAL '1 second' * $5
        GROUP BY 1
    ) s ON s.user_id = users.id::TEXT
    LEFT JOIN ur ON users.user_role_id = ur.id
    LEFT JOIN lp ON users.list_role_id = lp.list_role_id
    LEFT JOIN lr ON lp.list_role_id = lr.id
    WHERE ($1 = '' OR users.type = $1::user_type)
        AND ($2 = '' OR users.status = $2::user_status)
        AND ($3 = 0 OR users.user_role_id = $3)
        AND ($4 = 0 OR users.list_role_id = $4)
    ORDER BY %order%, users.id;

-- name: get-user
WITH sel AS (
    SELECT * FROM users
    WHERE
    (
        CASE
            WHEN $1::INT != 0 THEN users.id = $1
            WHEN $2::TEXT != '' THEN username = $2
            WHEN $3::TEXT != '' THEN email = $3
        END
    )
)
SELECT
    sel.*,
    ur.id AS user_role_id,
    ur.name AS user_role_name,
    ur.permissions AS user_role_permissions,
    lr.id AS list_role_id,
    lr.name AS list_role_name,
    lp.list_role_perms,
    EXISTS(SELECT 1 FROM user_passkeys WHERE user_id = sel.id) AS has_passkey
FROM sel
    LEFT JOIN roles ur ON sel.user_role_id = ur.id AND ur.type = 'user' AND ur.parent_id IS NULL
    LEFT JOIN (
        SELECT r.id, r.name, r.permissions, r.list_id, l.name AS list_name
        FROM roles r
        LEFT JOIN lists l ON r.list_id = l.id
        WHERE r.type = 'list' AND r.parent_id IS NULL
    ) lr ON sel.list_role_id = lr.id
    LEFT JOIN LATERAL (
        SELECT JSONB_AGG(
                JSONB_BUILD_OBJECT(
                    'id', COALESCE(cr.list_id, lr.list_id),
                    'name', COALESCE(cl.name, lr.list_name),
                    'permissions', COALESCE(cr.permissions, lr.permissions)
                )
            ) AS list_role_perms
        FROM roles cr
        LEFT JOIN lists cl ON cr.list_id = cl.id
        WHERE cr.parent_id = lr.id AND cr.type = 'list'
        GROUP BY lr.id
    ) lp ON TRUE;


-- name: get-api-tokens
SELECT username, password FROM users WHERE status='enabled' AND type='api';

-- name: login-user
UPDATE users SET loggedin_at = NOW()
    WHERE username = $1 AND status = 'enabled' AND type = 'user' AND password_login
        AND CRYPT($2, password) = password
    RETURNING *, EXISTS(SELECT 1 FROM user_passkeys WHERE user_id = users.id) AS has_passkey;

-- name: update-user-profile
UPDATE users SET name=$2,
    password=(CASE WHEN $3 = TRUE THEN (CASE WHEN $4 != '' THEN CRYPT($4, GEN_SALT('bf')) ELSE password END) ELSE NULL END)
    WHERE id=$1 AND status='enabled';

-- name: update-user-login
UPDATE users SET loggedin_at=NOW(), avatar=NULLIF($2, '') WHERE id=$1;

-- name: set-user-twofa
-- Update 2FA and revoke all of the user's sessions except $4 atomically.
WITH changed AS (
    UPDATE users SET twofa_type=$2::twofa_type, twofa_key=$3, updated_at=NOW()
    WHERE id=$1 RETURNING id
)
DELETE FROM sessions WHERE data->>'user_id' = (SELECT id::TEXT FROM changed) AND id != $4;

-- name: delete-user-sessions
DELETE FROM sessions WHERE data->>'user_id' = $1 AND id != $2
    AND ($3 = '' OR ENCODE(SHA256(CONVERT_TO(id, 'UTF8')), 'hex') = $3);

-- name: get-user-sessions
-- Session IDs are secrets, so only their hashes are returned.
SELECT ENCODE(SHA256(CONVERT_TO(id, 'UTF8')), 'hex') AS id,
    COALESCE(data->>'ip', '') AS ip,
    COALESCE(data->>'user_agent', '') AS user_agent,
    COALESCE(data->>'os', '') AS os,
    COALESCE(data->>'browser', '') AS browser,
    COALESCE(data->>'method', '') AS method,
    created_at::TIMESTAMPTZ AS created_at,
    (data->>'last_active')::TIMESTAMPTZ AS last_active
FROM sessions WHERE data->>'user_id' = $1 AND created_at >= NOW() - INTERVAL '1 second' * $2
ORDER BY last_active DESC NULLS LAST, created_at DESC;

-- name: insert-user-log
INSERT INTO user_log (user_id, username, event, ip, user_agent, meta)
    VALUES (NULLIF($1::INT, 0), $2, $3, $4, $5, $6);

-- name: query-user-log
-- Count separately so only the requested page is joined to the current user details.
WITH page AS (
    SELECT * FROM user_log
    WHERE ($1 = 0 OR user_id = $1) AND ($2 = '' OR event = $2)
    ORDER BY id DESC OFFSET $3 LIMIT $4
)
SELECT (SELECT COUNT(*) FROM user_log
        WHERE ($1 = 0 OR user_id = $1) AND ($2 = '' OR event = $2)) AS total,
    page.*, users.name AS user_name, users.avatar AS user_avatar, users.status AS user_status
FROM page LEFT JOIN users ON users.id = page.user_id
ORDER BY page.id DESC;

-- name: delete-user-log
-- Record the scope and actual count in the same statement as the deletion.
WITH cleared AS (
    DELETE FROM user_log WHERE ($1 = 0 OR user_id = $1)
        AND ($2::TIMESTAMPTZ IS NULL OR created_at < $2)
    RETURNING 1
)
INSERT INTO user_log (user_id, username, event, ip, user_agent, meta)
SELECT $3, $4, 'audit.cleared', $5, $6,
    JSONB_STRIP_NULLS(JSONB_BUILD_OBJECT('user_id', $1::INT, 'before', $2::TIMESTAMPTZ, 'count', COUNT(*)))
FROM cleared
    RETURNING (meta->>'count')::INT;

-- name: update-user-email
UPDATE users SET email=$3, updated_at=NOW()
    WHERE id=$1 AND email=$2 AND status='enabled' AND password_login=TRUE AND type='user';

-- name: get-passkeys
SELECT id, name, created_at, DECODE(credential->>'id', 'base64') AS credential_id
    FROM user_passkeys WHERE user_id=$1 ORDER BY id;

-- name: get-passkey
SELECT id, user_id, credential FROM user_passkeys WHERE credential->>'id' = $1;

-- name: create-passkey
INSERT INTO user_passkeys (user_id, name, credential) VALUES ($1, $2, $3)
    ON CONFLICT ((credential->>'id')) DO NOTHING;

-- name: delete-passkey
-- Lock in ID order so concurrent removals cannot delete the last required key.
WITH keys AS (
    SELECT id FROM user_passkeys WHERE user_id=$1 ORDER BY id FOR UPDATE
)
DELETE FROM user_passkeys WHERE user_id=$1 AND id=$2
    AND (NOT $3 OR (SELECT COUNT(*) FROM keys) > 1);

-- name: update-passkey
-- Save a credential's updated sign count after the owner re-verifies with it.
UPDATE user_passkeys SET credential=$3 WHERE id=$1 AND user_id=$2;

-- name: login-passkey
-- Save the credential's updated sign count and log its owner in.
WITH key AS (
    UPDATE user_passkeys SET credential=$2 WHERE id=$1 RETURNING user_id
)
UPDATE users SET loggedin_at = NOW()
    WHERE id=(SELECT user_id FROM key) AND type='user' AND status='enabled' AND password_login=TRUE
    RETURNING *;
