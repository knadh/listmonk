import { createHmac } from 'node:crypto';
import { test, expect } from '@playwright/test';
import { openMenu, confirm, getMail, psql, resetDB, resetDBBlank } from '../helpers.js';

const USERS = '/admin/users';
const USER_ROLES = '/admin/users/roles';
const LIST_ROLES = '/admin/users/roles/lists';

function roleRow(page, name) {
  const rows = page.getByTestId('role-row');
  return name ? rows.filter({ hasText: name }) : rows;
}

function userRow(page, name) {
  const rows = page.getByTestId('user-row');
  return name ? rows.filter({ hasText: name }) : rows;
}

// Open a role's edit view by name (via the listing), reloading it from the server.
async function gotoRoleEdit(page, base, name) {
  await page.goto(base);
  const id = await roleRow(page, name).getAttribute('data-id');
  await page.goto(`${base}/${id}`);
}

// Open a user's edit view by name, reloading it from the server.
async function gotoUserEdit(page, name) {
  await page.goto(USERS);
  const id = await userRow(page, name).getAttribute('data-id');
  await page.goto(`${USERS}/${id}`);
}

async function login(page, username, password) {
  await page.goto('/admin/login?next=/admin/lists');
  await page.locator('input[name=username]').fill(username);
  await page.locator('input[name=password]').fill(password);
  await Promise.all([
    page.waitForURL('**/admin/lists'),
    page.locator('form[action="/admin/login"] button[type=submit]').click(),
  ]);
}

test.describe.configure({ mode: 'serial' });

test.describe('First-time user setup', () => {
  // Start unauthenticated: the blank DB has no users yet.
  test.use({ storageState: { cookies: [], origins: [] } });

  test.beforeAll(async () => {
    await resetDBBlank();
  });

  test('creates the initial superadmin user', async ({ page }) => {
    await page.goto('/admin/login');

    await page.locator('input[name=email]').fill('super@domain.com');
    await page.locator('input[name=username]').fill('super');
    await page.locator('input[name=password]').fill('super123');
    await page.locator('input[name=password2]').fill('super123');
    await Promise.all([
      page.waitForURL((url) => !url.pathname.includes('/login')),
      page.locator('button[type=submit]').click(),
    ]);

    // The new user is the "Super Admin" (role id 1).
    await page.goto(USERS);
    const row = userRow(page, 'super');
    await openMenu(row);
    await Promise.all([page.waitForURL('**/admin/users/*'), row.getByTestId('btn-edit').click()]);
    await expect(page.locator('select[name=user_role]')).toHaveValue('1');
  });
});

test('rejects password resets for disabled accounts', async ({ browser, page }) => {
  await resetDB(browser);
  await page.context().clearCookies();
  const email = 'reset@example.org';
  const forgot = () => page.request.post('/admin/forgot', { form: { email } });
  psql(`UPDATE users SET email='${email}' WHERE username='admin'`);
  const previous = (await getMail())[0]?.ID;
  const active = await forgot();
  await expect.poll(async () => (await getMail())[0]?.ID).not.toBe(previous);
  const [mail] = await getMail();
  expect(mail.Content.Headers.To[0]).toContain(email);
  const body = mail.Content.Body.replace(/=\r?\n/g, '').replace(/=3D/g, '=');
  const token = body.match(/reset\?token=([\w-]+)/)[1];
  const link = `/admin/reset?token=${token}&email=${email}`;

  // Disable directly to keep the issued token valid past the normal admin cleanup.
  psql("UPDATE users SET status='disabled' WHERE username='admin'");
  const disabled = await forgot();
  expect(disabled.status()).toBe(200);
  expect(await disabled.text()).toEqual(await active.text());
  expect((await getMail())[0].ID).toBe(mail.ID);

  const form = { password: 'newpassword', password2: 'newpassword' };
  for (const response of [await page.request.get(link), await page.request.post(link, { form, maxRedirects: 0 })]) {
    expect(response.status()).toBe(403);
    expect(await response.text()).toContain('Invalid login or password');
  }

  psql("UPDATE users SET status='enabled' WHERE username='admin'");
  expect((await page.request.get('/api/profile')).status()).toBe(403);
  await login(page, 'admin', 'listmonk');
});

test.describe('Passkeys', () => {
  test.beforeEach(async ({ browser }) => {
    await resetDB(browser);
  });

  async function addPasskey(page) {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('WebAuthn.enable');
    await cdp.send('WebAuthn.addVirtualAuthenticator', { options: {
      protocol: 'ctap2', transport: 'internal', hasResidentKey: true,
      hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true,
    } });

    await page.getByRole('button', { name: 'Add', exact: true }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByLabel('Passkey name').fill('Work laptop');
    await dialog.getByLabel('Current password').fill('listmonk');
    await dialog.getByRole('button', { name: 'Continue' }).click();
    await expect(page.getByText('Work laptop', { exact: true })).toBeVisible();
  }

  test('requires enrollment and a verified passkey for the selected role', async ({ page }) => {
    await page.goto('/admin/settings');
    await page.getByRole('tab', { name: 'Security' }).click();
    await page.getByRole('switch', { name: 'Enable passkey login' }).check();
    await page.getByRole('switch', { name: 'Mandate two-factor authentication' }).check();
    await page.getByRole('checkbox', { name: 'Super Admin' }).check();
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await page.waitForURL((url) => url.pathname === '/admin/user/profile');
    await expect(page.getByRole('alert')).toContainText('Two-factor authentication is required');
    expect((await page.request.get('/api/settings')).status()).toBe(403);

    await addPasskey(page);
    expect((await page.request.get('/api/settings')).status()).toBe(200);
    expect((await page.request.delete('/api/profile/passkeys/1', { data: { password: 'listmonk' } })).status()).toBe(403);

    await page.context().clearCookies();
    await page.goto('/admin/login?next=/admin/lists');
    await page.getByLabel('Username').fill('admin');
    await page.getByLabel('Password').fill('listmonk');
    await page.getByRole('button', { name: 'Login' }).click();
    await expect(page.getByRole('alert')).toContainText('Sign in with a passkey');
    expect((await page.request.get('/api/settings')).status()).toBe(403);
    await page.getByRole('button', { name: 'Sign in with a passkey' }).click();
    await page.waitForURL((url) => url.pathname === '/admin/lists');
    await page.goto(USERS);
    await expect(userRow(page, 'admin').locator('[data-label="Passkeys"]')).toHaveText('1');
  });

  async function configurePasskeyLogin(page, { passwordLogin }) {
    await page.goto('/admin/settings');
    await page.getByRole('tab', { name: 'Security' }).click();
    await page.getByRole('switch', { name: 'Enable passkey login' }).check();
    await page.getByRole('switch', { name: 'Enable password login' }).setChecked(passwordLogin);
    if (!passwordLogin) await confirm(page);
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByText('"Settings" updated', { exact: true })).toBeVisible();

    await page.goto('/admin/user/profile');
  }

  test('adds, uses and revokes a passkey with password login disabled', async ({ page, browser }) => {
    await configurePasskeyLogin(page, { passwordLogin: false });
    await expect(page.getByRole('group', { name: 'Authenticator app (TOTP)' })).toHaveCount(0);

    const dialog = page.getByRole('dialog');
    const name = page.getByText('Work laptop', { exact: true });
    const keys = '/api/profile/passkeys';
    const wrongPassword = { data: { name: 'Work laptop', password: 'incorrect' } };
    expect((await page.request.post(`${keys}/begin`, wrongPassword)).status()).toBe(403);
    expect((await page.request.post(keys, { data: {} })).status()).toBe(400);

    await addPasskey(page);

    const begin = await page.request.post(`${keys}/begin`, { data: { name: 'Another', password: 'listmonk' } });
    const { data } = await begin.json();
    expect(data.excludeCredentials).toHaveLength(1);
    expect(data.authenticatorSelection.userVerification).toBe('required');
    expect(data.authenticatorSelection.residentKey).toBe('required');

    const signIn = async () => {
      await page.context().clearCookies();
      await page.goto('/admin/login?next=/admin/user/profile');
      await expect(page.locator('input[name=password]')).toHaveCount(0);
      await page.getByRole('button', { name: 'Sign in with a passkey' }).click();
    };

    const other = await browser.newContext({ storageState: await page.context().storageState() });

    // A user-verified passkey is multi-factor, so TOTP is skipped.
    psql("UPDATE users SET twofa_type='totp' WHERE username='admin'");
    const assertion = page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/admin/login'));
    try {
      await signIn();
      await page.waitForURL((url) => url.pathname === '/admin/user/profile');
    } finally {
      psql("UPDATE users SET twofa_type='none' WHERE username='admin'");
    }
    const replay = await page.request.post('/admin/login', {
      form: Object.fromEntries(new URLSearchParams((await assertion).postData())), maxRedirects: 0,
    });
    expect(await replay.text()).toContain('Could not verify the passkey');
    expect((await page.request.delete(`${keys}/1`, wrongPassword)).status()).toBe(403);
    expect((await page.request.delete(`${keys}/999`, { data: { password: 'listmonk' } })).status()).toBe(404);
    expect((await other.request.get('/api/profile')).status()).toBe(200);
    await page.getByRole('button', { name: 'Remove' }).click();
    await dialog.getByRole('radio', { name: 'Password', exact: true }).check();
    await dialog.getByLabel('Current password').fill('listmonk');
    await dialog.getByRole('button', { name: 'Remove' }).click();
    await expect(name).toHaveCount(0);
    expect((await other.request.get('/api/profile')).status()).toBe(403);
    await other.close();

    await signIn();
    await expect(page.getByRole('alert')).toContainText('Could not verify the passkey');
  });

  async function setupPasskey(page) {
    await configurePasskeyLogin(page, { passwordLogin: true });
    await addPasskey(page);
  }

  // Sign a verification challenge with the existing passkey.
  function assertPasskey(page) {
    return page.evaluate(async () => {
      const resp = await fetch('/api/profile/passkeys/verify', { method: 'POST' });
      const { data } = await resp.json();
      const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(data);
      return (await navigator.credentials.get({ publicKey })).toJSON();
    });
  }

  // Generate the authenticator code for the Base32 secret shown during setup.
  async function fillTotp(page, secret) {
    secret ??= await page.getByRole('button', { name: 'Secret key' }).innerText();
    const bits = [...secret].map((c) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0')).join('');
    const key = Buffer.from(bits.match(/.{8}/g).map((b) => parseInt(b, 2)));
    const counter = Buffer.alloc(8);
    counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
    const hash = createHmac('sha1', key).update(counter).digest();
    const code = (hash.readUInt32BE(hash[19] & 15) & 0x7fffffff) % 1000000;
    await page.getByLabel('TOTP code').fill(String(code).padStart(6, '0'));
  }

  test('enables, resets and disables TOTP with a passkey', async ({ page }) => {
    await setupPasskey(page);
    const toggle = page.getByRole('switch', { name: 'Authenticator app (TOTP)' });
    const reset = page.getByRole('button', { name: 'Reset TOTP' });
    const passkey = page.getByRole('radio', { name: 'Existing passkey' });
    const uri = '/api/users/1/twofa';

    await toggle.check();
    await expect(passkey).toBeChecked();
    await expect(page.getByLabel('TOTP code')).toBeFocused();

    // A passkey verifies identity, but the new authenticator code is still required.
    const missingCode = await page.request.put(uri, { data: { passkey: await assertPasskey(page) } });
    expect(missingCode.status()).toBe(400);
    await fillTotp(page);
    const enabled = page.waitForRequest((r) => r.url().endsWith(uri) && r.method() === 'PUT');
    await page.getByRole('button', { name: 'Enable', exact: true }).click();
    await expect(reset).toBeVisible();

    // A successful assertion cannot be reused to disable TOTP.
    const data = (await enabled).postDataJSON();
    expect(data.password).toBeUndefined();
    expect((await page.request.delete(uri, { data: { passkey: data.passkey } })).status()).toBe(403);

    await reset.click();
    await expect(passkey).toBeChecked();
    await fillTotp(page);
    await page.locator('form').filter({ has: passkey }).getByRole('button', { name: 'Save', exact: true }).click();
    await expect(reset).toBeVisible();

    await toggle.uncheck();
    await expect(passkey).toBeChecked();
    const disable = page.getByRole('button', { name: 'Disable', exact: true });
    await disable.click();
    await expect(disable).toHaveCount(0);
    await expect(toggle).not.toBeChecked();
  });

  test('hides TOTP settings but preserves enrollment while password login is off', async ({ page }) => {
    await setupPasskey(page);
    const app = page.getByRole('group', { name: 'Authenticator app (TOTP)' });
    await expect(app).toContainText('Require a one-time code when signing in with a password. Passkey logins are unaffected.');
    await app.getByRole('switch').check();
    const secret = await app.getByRole('button', { name: 'Secret key' }).innerText();
    await fillTotp(page, secret);
    await app.getByRole('button', { name: 'Enable', exact: true }).click();
    await expect(app.getByRole('button', { name: 'Reset TOTP' })).toBeVisible();

    await configurePasskeyLogin(page, { passwordLogin: false });
    await expect(app).toHaveCount(0);
    expect((await page.request.get('/api/users/1/twofa/totp')).status()).toBe(403);
    await expect(page.getByText('Work laptop', { exact: true })).toBeVisible();
    await configurePasskeyLogin(page, { passwordLogin: true });
    await expect(app.getByRole('switch')).toBeChecked();

    // The original authenticator still works after password login is restored.
    await page.context().clearCookies();
    await page.goto('/admin/login?next=/admin/lists');
    await page.getByLabel('Username').fill('admin');
    await page.getByLabel('Password').fill('listmonk');
    await page.getByRole('button', { name: 'Login' }).click();
    await fillTotp(page, secret);
    await page.getByRole('button', { name: 'Continue' }).click();
    await page.waitForURL('**/admin/lists');
  });

  test('keeps password verification for TOTP without a passkey', async ({ page }) => {
    await page.goto('/admin/user/profile');
    const toggle = page.getByRole('switch', { name: 'Authenticator app (TOTP)' });
    const reset = page.getByRole('button', { name: 'Reset TOTP' });
    await toggle.check();
    await expect(page.getByRole('radio')).toHaveCount(0);
    await fillTotp(page);
    const form = page.locator('form').filter({ has: page.getByLabel('TOTP code') });
    await form.getByLabel('Current password').fill('listmonk');
    await form.getByRole('button', { name: 'Enable', exact: true }).click();
    await expect(reset).toBeVisible();

    await toggle.uncheck();
    const disable = page.getByRole('button', { name: 'Disable', exact: true });
    await page.locator('form').filter({ has: disable }).getByLabel('Current password').fill('listmonk');
    await disable.click();
    await expect(disable).toHaveCount(0);
    await expect(toggle).not.toBeChecked();
  });

  test('re-confirms passkey changes with an existing passkey instead of the password', async ({ page }) => {
    await setupPasskey(page);

    const keys = '/api/profile/passkeys';
    // Neither a password nor a passkey.
    expect((await page.request.post(`${keys}/begin`, { data: { name: 'Another' } })).status()).toBe(403);

    const passkey = await assertPasskey(page);
    const begin = await page.request.post(`${keys}/begin`, { data: { name: 'Another', passkey } });
    expect(begin.status()).toBe(200);
    expect((await begin.json()).data.excludeCredentials).toHaveLength(1);

    // The verification challenge is single-use.
    expect((await page.request.post(`${keys}/begin`, { data: { name: 'Another', passkey } })).status()).toBe(403);

    // Verification defaults to an existing passkey and the password box is revealed only on choosing it.
    const dialog = page.getByRole('dialog');
    const password = dialog.getByLabel('Current password');
    await page.getByRole('button', { name: 'Remove' }).click();
    await expect(dialog.getByRole('radio', { name: 'Existing passkey' })).toBeChecked();
    await expect(password).toBeHidden();
    await dialog.getByRole('radio', { name: 'Password', exact: true }).check();
    await expect(password).toBeVisible();

    // Remove the passkey by verifying with the existing passkey.
    await dialog.getByRole('radio', { name: 'Existing passkey' }).check();
    await expect(password).toBeHidden();
    await dialog.getByRole('button', { name: 'Remove' }).click();
    await expect(page.getByText('Work laptop', { exact: true })).toHaveCount(0);

    // With no passkeys left, there's no choice and the password is required.
    await page.getByRole('button', { name: 'Add', exact: true }).click();
    await expect(dialog.getByRole('radio')).toHaveCount(0);
    await expect(password).toBeVisible();
    await expect(password).toHaveJSProperty('required', true);
  });
});

test.describe('Users, roles & login', () => {
  test.beforeAll(async ({ browser }) => {
    await resetDB(browser);
  });

  test('adds user roles', async ({ page }) => {
    // "first": accept the default permissions.
    await page.goto(USER_ROLES);
    await page.getByTestId('btn-new').click();
    await page.locator('input[name=name]').fill('first');
    await Promise.all([
      page.waitForURL((url) => url.pathname.endsWith('/users/roles')),
      page.getByTestId('btn-save').click(),
    ]);

    // "second": every permission checked.
    await page.getByTestId('btn-new').click();
    await page.locator('input[name=name]').fill('second');
    const boxes = page.locator('form input[type=checkbox]');
    for (let i = 0, n = await boxes.count(); i < n; i += 1) {
      await boxes.nth(i).check();
    }
    await Promise.all([
      page.waitForURL((url) => url.pathname.endsWith('/users/roles')),
      page.getByTestId('btn-save').click(),
    ]);

    await expect(roleRow(page)).toHaveCount(3);

    // Reopen "second": every permission checkbox came back checked.
    await gotoRoleEdit(page, USER_ROLES, 'second');
    await expect(page.locator('form input[type=checkbox]:checked')).not.toHaveCount(0);
    await expect(page.locator('form input[type=checkbox]:not(:checked)')).toHaveCount(0);
  });

  test('edits a user role', async ({ page }) => {
    await page.goto(USER_ROLES);
    const row = roleRow(page, 'first');
    await openMenu(row);
    await row.getByTestId('btn-edit').click();

    await page.locator('input[value="users:get"]').check();
    await Promise.all([
      page.waitForResponse((r) => /\/api\/roles\/users\/\d+/.test(r.url()) && r.request().method() === 'PUT'),
      page.getByTestId('btn-save').click(),
    ]);

    // Reopen the role: "users:get" (not a default) is checked, proving the edit stuck.
    await gotoRoleEdit(page, USER_ROLES, 'first');
    await expect(page.locator('input[value="users:get"]')).toBeChecked();
  });

  test('clones and deletes a user role', async ({ page }) => {
    await page.goto(USER_ROLES);

    const clone = roleRow(page).last();
    page.once('dialog', (d) => d.accept('second copy'));
    await openMenu(clone);
    await clone.getByTestId('btn-clone').click();
    await expect(roleRow(page)).toHaveCount(4);
    await expect(roleRow(page, 'second copy')).toBeVisible();

    const last = roleRow(page).last();
    await openMenu(last);
    await last.getByTestId('btn-delete').click();
    await confirm(page);
    await expect(roleRow(page)).toHaveCount(3);
    await expect(roleRow(page, 'second copy')).toHaveCount(0);
  });

  test('adds list roles', async ({ page }) => {
    // "first": a single list.
    await page.goto(LIST_ROLES);
    await page.getByTestId('btn-new').click();
    await page.locator('input[name=name]').fill('first');
    await page.getByTestId('btn-add-list').click();
    await Promise.all([
      page.waitForURL((url) => url.pathname.endsWith('/roles/lists')),
      page.getByTestId('btn-save').click(),
    ]);

    // "second": both lists.
    await page.getByTestId('btn-new').click();
    await page.locator('input[name=name]').fill('second');
    await page.getByTestId('btn-add-list').click();
    await page.getByTestId('btn-add-list').click();
    await Promise.all([
      page.waitForURL((url) => url.pathname.endsWith('/roles/lists')),
      page.getByTestId('btn-save').click(),
    ]);

    await expect(roleRow(page)).toHaveCount(2);

    // Reopen each: "first" lists one row, "second" lists both.
    await gotoRoleEdit(page, LIST_ROLES, 'first');
    await expect(page.locator('form tbody tr')).toHaveCount(1);
    await gotoRoleEdit(page, LIST_ROLES, 'second');
    await expect(page.locator('form tbody tr')).toHaveCount(2);
  });

  test('edits a list role', async ({ page }) => {
    await page.goto(LIST_ROLES);
    const row = roleRow(page, 'second');
    await openMenu(row);
    await row.getByTestId('btn-edit').click();

    // Drop the "manage" permission on the second list.
    await page.locator('tbody tr').nth(1).locator('input[value="list:manage"]').uncheck();
    await Promise.all([
      page.waitForResponse((r) => /\/api\/roles\/lists\/\d+/.test(r.url()) && r.request().method() === 'PUT'),
      page.getByTestId('btn-save').click(),
    ]);

    // Reopen the role: both lists keep "view", exactly one lost "manage".
    await gotoRoleEdit(page, LIST_ROLES, 'second');
    await expect(page.locator('input[value="list:get"]:checked')).toHaveCount(2);
    await expect(page.locator('input[value="list:manage"]:checked')).toHaveCount(1);
  });

  test('clones and deletes a list role', async ({ page }) => {
    await page.goto(LIST_ROLES);

    const clone = roleRow(page).last();
    page.once('dialog', (d) => d.accept('second copy'));
    await openMenu(clone);
    await clone.getByTestId('btn-clone').click();
    await expect(roleRow(page)).toHaveCount(3);
    await expect(roleRow(page, 'second copy')).toBeVisible();

    const last = roleRow(page).last();
    await openMenu(last);
    await last.getByTestId('btn-delete').click();
    await confirm(page);
    await expect(roleRow(page)).toHaveCount(2);
    await expect(roleRow(page, 'second copy')).toHaveCount(0);
  });

  test('adds users', async ({ page }) => {
    const cases = [
      { name: 'first', userRole: 'first', listRole: 'first' },
      { name: 'second', userRole: 'second', listRole: 'second' },
      { name: 'third', userRole: 'first', listRole: 'first' },
    ];

    for (const c of cases) {
      await page.goto(USERS);
      await page.getByTestId('btn-new').click();
      await page.locator('input[name=username]').fill(c.name);
      await page.locator('input[name=name]').fill(c.name);
      await page.locator('input[name=email]').fill(`${c.name}@domain.com`);
      await page.getByTestId('password-login').check();
      await page.locator('input[name=password]').fill(`${c.name}000000`);
      await page.locator('input[name=password2]').fill(`${c.name}000000`);
      await page.locator('select[name=user_role]').selectOption({ label: c.userRole });
      await page.locator('select[name=list_role]').selectOption({ label: c.listRole });
      await Promise.all([
        page.waitForURL((url) => url.pathname.endsWith('/admin/users')),
        page.getByTestId('btn-save').click(),
      ]);
    }

    // admin + 3 created.
    await expect(userRow(page)).toHaveCount(4);

    // The listing renders each user's role badges. Read the rows and confirm the
    // roles match (usernames and role names overlap, so match on the username link).
    const rows = await userRow(page).evaluateAll((els) => els.map((el) => ({
      username: el.querySelector('.avatar-label > a[href*="/admin/users/"]').textContent.trim(),
      userRole: el.querySelector('a[href*="user_role_id"]')?.textContent.trim(),
      listRole: el.querySelector('a[href*="list_role_id"]')?.textContent.trim(),
    })));
    for (const c of cases) {
      const row = rows.find((r) => r.username === c.name);
      expect(row.userRole).toBe(c.userRole);
      expect(row.listRole).toBe(c.listRole);
    }
  });

  test('edits a user', async ({ page }) => {
    await gotoUserEdit(page, 'third');
    await page.getByTestId('password-login').uncheck();
    await page.locator('select[name=user_role]').selectOption({ label: 'second' });
    await page.locator('select[name=list_role]').selectOption({ label: 'second' });
    await Promise.all([
      page.waitForEvent('load'),
      page.waitForResponse((r) => /\/api\/users\/\d+/.test(r.url()) && r.request().method() === 'PUT'),
      page.getByTestId('btn-save').click(),
    ]);

    // Reopen the edit view: the new roles and disabled password login are reflected.
    await gotoUserEdit(page, 'third');
    await expect(page.getByTestId('password-login')).not.toBeChecked();
    await expect(page.locator('select[name=user_role] option:checked')).toContainText('second');
    await expect(page.locator('select[name=list_role] option:checked')).toContainText('second');
  });

  test('deletes a user', async ({ page }) => {
    await page.goto(USERS);
    const row = userRow(page, 'third');
    await openMenu(row);
    await row.getByTestId('btn-delete').click();
    await confirm(page);

    await expect(userRow(page)).toHaveCount(3);
    await expect(userRow(page, 'third')).toHaveCount(0);
  });

  test('logs in as a single-list user', async ({ browser }) => {
    const context = await browser.newContext({ storageState: { cookies: [], origins: [] } });
    const page = await context.newPage();
    await login(page, 'first', 'first000000');

    // Only the one list granted by the list role, with no create button.
    await expect(page.getByTestId('list-row')).toHaveCount(1);
    await expect(page.getByTestId('list-row')).toContainText('Default list');
    await expect(page.getByTestId('btn-new')).toHaveCount(0);
    await expect(page.getByTestId('list-row').getByTestId('btn-edit')).toHaveCount(1);

    await context.close();
  });

  test('logs in as an all-permissions user', async ({ browser }) => {
    const context = await browser.newContext({ storageState: { cookies: [], origins: [] } });
    const page = await context.newPage();
    await login(page, 'second', 'second000000');

    // The superadmin-equivalent role sees every list with full actions.
    await expect(page.getByTestId('list-row')).toHaveCount(2);
    await expect(page.getByTestId('list-row').getByTestId('btn-edit')).toHaveCount(2);
    await expect(page.getByTestId('list-row').getByTestId('btn-delete')).toHaveCount(2);

    await context.close();
  });
});

test.describe('User sessions and TOTP', () => {
  test.beforeEach(async ({ browser }) => {
    await resetDB(browser);
  });

  test('counts live sessions and keeps only the current session when clearing own sessions', async ({ page, browser }) => {
    const other = await browser.newPage();
    await login(other, 'admin', 'listmonk');
    psql(`INSERT INTO sessions (id, data, created_at) VALUES ('old', '{"user_id":1}', NOW() - INTERVAL '30 days')`);
    await page.goto(USERS);
    const row = userRow(page, 'admin');
    const sessions = row.locator('[data-label="Sessions"]');
    await expect(sessions).toHaveText('2');
    await openMenu(row);
    await row.getByTestId('btn-clear-sessions').click();
    await confirm(page);
    await expect(sessions).toHaveText('1');
    await expect(row.getByTestId('btn-clear-sessions')).toHaveCount(0);
    expect((await other.request.get('/api/profile')).status()).toBe(403);
    await other.close();
  });

  test('lists sessions with login details and clears a single session', async ({ page, browser }) => {
    const other = await browser.newPage();
    await login(other, 'admin', 'listmonk');
    await page.goto(USERS);
    await userRow(page, 'admin').locator('[data-label="Sessions"] a').click();
    await expect(page.locator('h1.page-title')).toHaveText('admin');
    await expect(page.getByRole('tab', { name: 'Sessions' })).toHaveAttribute('aria-selected', 'true');
    const rows = page.getByTestId('session-row');
    await expect(rows).toHaveCount(2);
    await expect(rows.first().locator('[data-label="Login method"]')).toHaveText('Password');
    await expect(rows.first().locator('[data-label="IP address"]')).not.toHaveText('—');

    // The current session can't be cleared.
    const current = rows.filter({ hasText: 'Current session' });
    await expect(current.getByTestId('btn-clear-session')).toHaveCount(0);

    const row = rows.filter({ hasNotText: 'Current session' });
    await openMenu(row);
    await row.getByTestId('btn-clear-session').click();
    await confirm(page);
    await expect(rows).toHaveCount(1);
    expect((await other.request.get('/api/profile')).status()).toBe(403);
    await other.close();
  });

  test('lists and clears own sessions on the profile', async ({ page, browser }) => {
    const other = await browser.newPage();
    await login(other, 'admin', 'listmonk');
    await page.goto('/admin/user/profile');
    const rows = page.getByTestId('profile-sessions').getByTestId('session-row');
    await expect(rows).toHaveCount(2);
    await expect(rows.filter({ hasText: 'Current session' }).getByTestId('btn-clear-session')).toHaveCount(0);

    const row = rows.filter({ hasNotText: 'Current session' });
    await openMenu(row);
    await row.getByTestId('btn-clear-session').click();
    await confirm(page);
    await expect(rows).toHaveCount(1);
    expect((await other.request.get('/api/profile')).status()).toBe(403);
    await expect(page.getByTestId('profile-sessions').getByTestId('btn-clear-all')).toHaveCount(0);

    // Clear all sessions except the current one.
    await login(other, 'admin', 'listmonk');
    await page.reload();
    await expect(rows).toHaveCount(2);
    await page.getByTestId('profile-sessions').getByTestId('btn-clear-all').click();
    await confirm(page);
    await expect(rows).toHaveCount(1);
    await expect(rows).toContainText('Current session');
    expect((await other.request.get('/api/profile')).status()).toBe(403);
    await other.close();
  });

  test('restricts session clearing and TOTP removal to managers', async ({ page, browser }) => {
    psql(`INSERT INTO roles (name, permissions) VALUES ('Reader', '{users:get,lists:get_all}');
          INSERT INTO users (username, name, email, password_login, password, user_role_id, status)
          SELECT 'reader', 'Reader', 'reader@example.org', TRUE, password, (SELECT id FROM roles WHERE name='Reader'), 'enabled'
          FROM users WHERE username='admin'`);
    const reader = await browser.newPage();
    await login(reader, 'reader', 'listmonk');
    await page.goto(USERS);
    const row = userRow(page, 'reader');
    await openMenu(row);
    await row.getByTestId('btn-clear-sessions').click();
    await confirm(page);
    await expect(row.locator('[data-label="Sessions"]')).toHaveText('0');
    expect((await reader.request.get('/api/profile')).status()).toBe(403);

    await login(reader, 'reader', 'listmonk');
    psql("UPDATE users SET twofa_type='totp', twofa_key='test'");
    await reader.goto(USERS);
    await expect(userRow(reader)).toHaveCount(2);
    await expect(reader.getByTestId('btn-clear-sessions')).toHaveCount(0);
    await expect(reader.getByTestId('btn-remove-totp')).toHaveCount(0);
    for (const action of ['sessions', 'totp']) {
      expect((await reader.request.delete(`/api/users/1/${action}`)).status()).toBe(403);
      expect((await page.request.delete(`/api/users/999/${action}`)).status()).toBe(404);
    }

    await page.goto(USERS);
    await expect(userRow(page, 'admin').getByTestId('btn-remove-totp')).toHaveCount(0);
    expect((await page.request.delete('/api/users/1/totp')).status()).toBe(400);
    await expect(row.locator('[data-label="TOTP"]')).toContainText('Enabled');
    await openMenu(row);
    await row.getByTestId('btn-remove-totp').click();
    await confirm(page);
    await expect(row.locator('[data-label="TOTP"]')).toHaveText('Disabled');
    expect((await reader.request.get('/api/profile')).status()).toBe(403);
    await expect(row.locator('[data-label="Sessions"]')).toHaveText('0');
    await expect(row.getByTestId('btn-remove-totp')).toHaveCount(0);
    for (const field of ['twofa_type', 'num_sessions']) {
      await page.locator(`a[data-sort-field="${field}"]`).click();
      await expect(userRow(page).first()).toContainText('reader@example.org');
    }
    await page.locator('a[data-sort-field="email"]').click();
    await expect(userRow(page).first()).toContainText('admin@listmonk');
    await reader.close();
  });
});

test.describe('Users: bulk deletion', () => {
  test.beforeEach(async ({ browser }) => {
    await resetDB(browser);
  });

  test('deletes only checked users in the filtered view and protects the last admin', async ({ page }) => {
    const data = async (res) => {
      expect(res.ok(), await res.text()).toBeTruthy();
      return (await res.json()).data;
    };
    const users = [];
    for (let i = 0; i < 3; i += 1) {
      users.push(await data(await page.request.post('/api/users', { data: {
        username: `bulk-${i}`, type: 'api', status: i < 2 ? 'disabled' : 'enabled', user_role_id: 1,
      } })));
    }
    await page.goto(`${USERS}?status=disabled`);
    await expect(userRow(page)).toHaveCount(2);
    await page.locator('thead input[type=checkbox]').check();
    await userRow(page, users[1].username).locator('input[name=id]').uncheck();
    await page.getByTestId('btn-bulk-actions').click();
    await page.getByTestId('btn-delete-users').click();
    await confirm(page);
    await expect(userRow(page)).toHaveCount(1);
    await page.goto(USERS);
    await expect(userRow(page)).toHaveCount(3);
    await expect(userRow(page, users[0].username)).toHaveCount(0);
    await expect(userRow(page, users[1].username)).toBeVisible();
    await expect(userRow(page, users[2].username)).toBeVisible();
    const res = await page.request.delete('/api/users?id=1');
    expect(res.ok()).toBe(false);
    await page.reload();
    await expect(userRow(page).filter({ has: page.getByRole('link', { name: 'admin', exact: true }) })).toBeVisible();
  });
});
