import { test, expect } from '@playwright/test';
import { confirm, psql, resetDB } from '../helpers.js';

function lastEntry() {
  return JSON.parse(psql('SELECT row_to_json(l) FROM user_log l ORDER BY id DESC LIMIT 1'));
}

test.beforeEach(async ({ browser }) => {
  await resetDB(browser);
});

test('clearing is scoped, unfiltered and atomic with its audit entry', async ({ page }) => {
  const api = page.request;
  psql(`INSERT INTO user_log (user_id, username, event, created_at)
        SELECT 1, 'admin', 'test.event', '2000-01-01' FROM generate_series(1, 60)`);
  for (const path of ['/admin/settings/audit', '/admin/users/1/audit']) {
    await page.goto(`${path}?event=test.event&per_page=all`);
    await expect(page.getByTestId('audit-log-row')).toHaveCount(20);
    await expect(page.getByTestId('btn-clear-all')).toHaveCount(0);
  }
  expect(await page.content()).not.toContain('window._user');
  expect((await api.delete('/api/audit?event=test.event')).status()).toBe(400);
  expect((await api.delete('/api/audit?before=invalid')).status()).toBe(400);
  const cleared = await api.delete('/api/users/1/audit?before=2001-01-01T00:00:00Z');
  expect(cleared).toBeOK();
  expect((await cleared.json()).data).toEqual({ count: 60 });
  expect(lastEntry()).toMatchObject({ event: 'audit.cleared', user_id: 1, meta: { user_id: 1, count: 60 } });

  const count = Number(psql('SELECT COUNT(*) FROM user_log'));
  psql("ALTER TABLE user_log ADD CONSTRAINT reject_clear CHECK (event <> 'audit.cleared') NOT VALID");
  try {
    expect((await api.delete('/api/audit')).status()).toBe(500);
    expect(Number(psql('SELECT COUNT(*) FROM user_log'))).toBe(count);
  } finally {
    psql('ALTER TABLE user_log DROP CONSTRAINT reject_clear');
  }
  await page.goto('/admin/settings/audit');
  await page.getByTestId('btn-clear-all').click();
  await expect(page.locator('dialog[open]')).toContainText(String(count));
  await confirm(page);
  await expect(page.getByTestId('audit-log-row')).toHaveCount(1);
  expect(lastEntry()).toMatchObject({ event: 'audit.cleared', user_id: 1, meta: { user_id: 0, count } });
});

test('maintenance page deletes audit log entries older than a date', async ({ page }) => {
  psql(`INSERT INTO user_log (user_id, username, event, created_at)
        SELECT 1, 'admin', 'test.old', '2000-01-01' FROM generate_series(1, 5)`);
  psql("INSERT INTO user_log (user_id, username, event) VALUES (1, 'admin', 'test.new')");

  await page.goto('/admin/settings/maintenance');
  const box = page.getByTestId('maintenance-audit-log');
  await box.locator('input[type=date]').fill('2001-01-01');
  const [res] = await Promise.all([
    page.waitForResponse((r) => r.url().includes('/api/audit?before=')),
    box.getByRole('button').click().then(() => confirm(page)),
  ]);
  expect((await res.json()).data).toEqual({ count: 5 });
  expect(Number(psql("SELECT COUNT(*) FROM user_log WHERE event = 'test.old'"))).toBe(0);
  expect(Number(psql("SELECT COUNT(*) FROM user_log WHERE event = 'test.new'"))).toBe(1);
  expect(lastEntry()).toMatchObject({ event: 'audit.cleared', meta: { count: 5 } });
});

test('role changes and self-revocation preserve the actor and effective grants', async ({ page }) => {
  const api = page.request;
  const role = await api.post('/api/roles/users', { data: { name: 'Reader', permissions: ['users:get'] } });
  const roleID = (await role.json()).data.id;
  const data = { username: 'auditbot', status: 'enabled', type: 'api', user_role_id: roleID };
  const bot = (await (await api.post('/api/users', { data })).json()).data;
  expect(lastEntry().meta.user_role_id).toBe(roleID);
  expect(await api.put(`/api/users/${bot.id}`, {
    data: { ...data, user_role_id: 1, password: 'ignoredtoken' },
  })).toBeOK();
  expect(lastEntry().meta).toMatchObject({
    previous_user_role_id: roleID, user_role_id: 1, list_role_id: null, password_changed: false,
  });

  await page.context().clearCookies();
  const headers = { Authorization: `token ${bot.username}:${bot.password}` };
  expect(await api.delete(`/api/users/${bot.id}`, { headers })).toBeOK();
  expect(lastEntry()).toMatchObject({ event: 'api.token_revoked', user_id: bot.id, username: bot.username });
  expect((await api.get('/api/users', { headers })).status()).toBe(403);
  expect(lastEntry()).toMatchObject({ event: 'api.token_revoked' });
  expect(psql('SELECT meta FROM user_log')).not.toContain(bot.password);
});

test('failed role writes leave no partial grants or success entries', async ({ page }) => {
  const prev = lastEntry();
  const data = { name: 'Invalid', lists: [{ id: 999999, permissions: ['list:get'] }] };
  expect((await page.request.post('/api/roles/lists', { data })).ok()).toBe(false);
  expect(psql("SELECT COUNT(*) FROM roles WHERE name='Invalid'")).toBe('0');
  expect((await page.request.delete('/api/roles/999999')).status()).toBe(404);
  expect(lastEntry()).toEqual(prev);
});

test('subscriber actions count affected rows and omit personal search terms', async ({ page }) => {
  const api = page.request;
  const data = { email: 'private@example.org', status: 'enabled', lists: [1] };
  const { id } = (await (await api.post('/api/subscribers', { data })).json()).data;
  for (const [params, selected, search] of [
    [`?id=${id}`, true, false],
    ['', false, false],
    [`?search=${data.email}`, false, true],
  ]) {
    expect(await api.get(`/api/subscribers/export${params}`)).toBeOK();
    const entry = lastEntry();
    expect(entry.event).toBe('subscribers.exported');
    expect(entry.meta).toEqual({
      selected, search, query: false, list_ids: null, subscription_status: '', status: '',
    });
  }
  expect(await api.get(`/api/subscribers/${id}/export`)).toBeOK();
  expect(lastEntry().meta).toEqual({ id });
  expect(await api.put('/api/subscribers/blocklist', { data: { ids: [id, id, 999999] } })).toBeOK();
  expect(lastEntry()).toMatchObject({ event: 'subscribers.blocklisted', meta: { count: 1 } });
  expect(await api.delete(`/api/subscribers?id=${id}&id=999999`)).toBeOK();
  expect(lastEntry()).toMatchObject({ event: 'subscribers.deleted', meta: { count: 1 } });
  expect(psql('SELECT meta FROM user_log')).not.toContain(data.email);
});

test('future sends return and record the persisted status', async ({ page }) => {
  const data = {
    name: 'Future', type: 'regular', subject: 'Test', body: 'Hello', lists: [1],
    send_at: new Date(Date.now() + 86400000).toISOString(),
  };
  const { id } = (await (await page.request.post('/api/campaigns', { data })).json()).data;
  const res = await page.request.put(`/api/campaigns/${id}/status`, { data: { status: 'running' } });
  expect((await res.json()).data.status).toBe('scheduled');
  expect(lastEntry()).toMatchObject({ event: 'campaign.scheduled', meta: { id } });
});

test('a corrupt ZIP never reports a completed import or records the filename', async ({ page }) => {
  const res = await page.request.post('/api/import/subscribers', { multipart: {
    params: JSON.stringify({ mode: 'subscribe', lists: [1], delim: ',' }),
    file: { name: 'private.zip', mimeType: 'application/zip', buffer: Buffer.from('bad zip') },
  } });
  expect(res.ok()).toBe(false);
  expect(lastEntry().event).toBe('subscribers.import_started');
  expect(lastEntry().meta).not.toHaveProperty('file');
});

test('saving unchanged settings does not record edits', async ({ page }) => {
  // The first save otherwise assigns UUIDs to the fixture servers.
  psql(`UPDATE settings SET value = jsonb_set(value, '{0,uuid}', to_jsonb(gen_random_uuid()))
        WHERE key IN ('smtp', 'bounce.mailboxes')`);
  const data = (await (await page.request.get('/api/settings')).json()).data;
  delete data['bounce.mailboxes'][0].password;
  const prev = lastEntry();
  expect(await page.request.put('/api/settings', { data })).toBeOK();
  expect(await page.request.put('/api/settings/app.site_name', {
    data: JSON.stringify(data['app.site_name']), headers: { 'Content-Type': 'application/json' },
  })).toBeOK();
  expect(lastEntry()).toEqual(prev);
});
