-- templates
-- name: get-templates
-- Only if the second param ($2 - noBody) is true, body and body_source is returned.
SELECT id, name, type, subject,
    (CASE WHEN $2 = false THEN body ELSE '' END) as body,
    (CASE WHEN $2 = false THEN body_source ELSE NULL END) as body_source,
    is_default, created_at, updated_at
    FROM templates WHERE ($1 = 0 OR id = $1) AND ($3 = '' OR type = $3::template_type)
    AND ($4 = '' OR TO_TSVECTOR(name) @@ PLAINTO_TSQUERY($4) OR name ILIKE ('%' || $4 || '%'))
    ORDER BY %order%;

-- name: create-template
INSERT INTO templates (name, type, subject, body, body_source) VALUES($1, $2, $3, $4, $5) RETURNING id;

-- name: update-template
UPDATE templates SET
    name=(CASE WHEN $2 != '' THEN $2 ELSE name END),
    subject=(CASE WHEN $3 != '' THEN $3 ELSE name END),
    body=(CASE WHEN $4 != '' THEN $4 ELSE body END),
    body_source=(CASE WHEN $5 != '' THEN $5 ELSE body_source END),
    updated_at=NOW()
WHERE id = $1;

-- name: set-default-template
-- The unique index requires clearing the old default before setting the new one.
WITH tpl AS (
    SELECT id FROM templates WHERE id=$1 AND type='campaign' FOR UPDATE
), cleared AS (
    UPDATE templates SET is_default=false WHERE is_default AND id != (SELECT id FROM tpl) RETURNING id
)
UPDATE templates SET is_default=true WHERE id=(SELECT id FROM tpl) AND id NOT IN (SELECT id FROM cleared);

-- name: delete-template
-- Delete a template as long as there's more than one. On deletion, set all campaigns
-- with that template to the default template instead. MJML campaigns can't use the default
-- template, so templates used by them can't be deleted.
WITH tpl AS (
    DELETE FROM templates WHERE id = $1 AND (SELECT COUNT(id) FROM templates) > 1 AND is_default = false
        AND NOT EXISTS (SELECT 1 FROM campaigns WHERE content_type = 'mjml' AND $1 IN (template_id, archive_template_id)) RETURNING id
),
def AS (
    SELECT id FROM templates WHERE is_default = true AND (type='campaign' OR type='campaign_visual') LIMIT 1
),
up AS (
    UPDATE campaigns SET template_id = (SELECT id FROM def) WHERE (SELECT id FROM tpl) > 0 AND template_id = $1
)
SELECT id FROM tpl;

