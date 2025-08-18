import { test, expect } from '@playwright/test';
import { openMenu, confirm, resetDB } from '../helpers.js';

const TEMPLATES = '/admin/templates';

// Find a template row by name.
function tplRow(page, name) {
  const rows = page.getByTestId('template-row');
  return name ? rows.filter({ hasText: name }) : rows;
}

// Map of template name -> id from the API.
async function templateIDs(page) {
  const { data } = await (await page.request.get('/api/templates')).json();
  return Object.fromEntries(data.map((t) => [t.name, t.id]));
}

test.describe.configure({ mode: 'serial' });

test.describe('Templates', () => {
  test.beforeAll(async ({ browser }) => {
    await resetDB(browser);
  });

  test('shows the seeded default templates', async ({ page }) => {
    await page.goto(TEMPLATES);

    await expect(tplRow(page)).toHaveCount(5);
    for (const name of ['Default campaign template', 'Default archive template',
      'Sample transactional template', 'Sample visual template', 'Sample MJML template']) {
      await expect(tplRow(page, name)).toBeVisible();
    }
  });

  test('clones a campaign template', async ({ page }) => {
    await page.goto(TEMPLATES);

    const row = tplRow(page, 'Default campaign template');
    // The clone name is entered via a native prompt().
    page.once('dialog', (d) => d.accept('cloned campaign'));
    await openMenu(row);
    await row.getByTestId('btn-clone').click();

    await expect(tplRow(page, 'cloned campaign')).toBeVisible();
  });

  test('clones a transactional template', async ({ page }) => {
    await page.goto(TEMPLATES);

    const row = tplRow(page, 'Sample transactional template');
    page.once('dialog', (d) => d.accept('cloned tx'));
    await openMenu(row);
    await row.getByTestId('btn-clone').click();

    await expect(tplRow(page, 'cloned tx')).toBeVisible();
  });

  test('edits a template name and body', async ({ page }) => {
    const ids = await templateIDs(page);
    await page.goto(`${TEMPLATES}/${ids['Default campaign template']}`);

    await page.locator('input[name=name]').fill('edited');

    // The body is a CodeMirror <code-editor>; set its value directly.
    const body = '<span>test</span><div class="wrap">{{ template "content" . }}</div>';
    await page.locator('code-editor').evaluate((el, v) => { el.value = v; }, body);

    // Saving PUTs then reloads the same page; wait for the reload before navigating.
    await Promise.all([
      page.waitForEvent('load'),
      page.getByTestId('btn-save').click(),
    ]);

    await page.goto(TEMPLATES);
    await expect(tplRow(page, 'edited')).toBeVisible();
  });

  test('previews templates with the edited and cloned bodies', async ({ page }) => {
    const ids = await templateIDs(page);

    // The edited template has a bare body (the raw "test" markup).
    const edited = await (await page.request.get(`/api/templates/${ids.edited}/preview`)).text();
    expect(edited).toContain('test');
    expect(edited).toContain('Hi there');

    // The clone kept the full campaign template (wrapper + unsubscribe footer).
    const cloned = await (await page.request.get(`/api/templates/${ids['cloned campaign']}/preview`)).text();
    expect(cloned).toContain('Hi there');
    expect(cloned).toContain('Unsubscribe');

    const mjml = await (await page.request.get(`/api/templates/${ids['Sample MJML template']}/preview`)).text();
    expect(mjml).toContain('Hi there');
    expect(mjml).toContain('Unsubscribe');
    expect(mjml).not.toContain('<mj-');

    // The cloned transactional template renders its sample content.
    const tx = await (await page.request.get(`/api/templates/${ids['cloned tx']}/preview`)).text();
    expect(tx).toContain('Order number');
  });

  test('sets a new default template', async ({ page }) => {
    await page.goto(TEMPLATES);

    const row = tplRow(page, 'cloned campaign');
    await openMenu(row);
    await row.getByTestId('btn-set-default').click();
    await confirm(page);

    // The new default can't be deleted; the previous default now can.
    await expect(tplRow(page, 'cloned campaign')).toContainText('Default');
    await expect(tplRow(page, 'cloned campaign').getByTestId('btn-delete')).toHaveCount(0);
    await expect(tplRow(page, 'edited').getByTestId('btn-delete')).toHaveCount(1);
  });

  test('deletes templates', async ({ page }) => {
    await page.goto(TEMPLATES);

    for (const name of ['Default archive template', 'Sample transactional template']) {
      const row = tplRow(page, name);
      await openMenu(row);
      await row.getByTestId('btn-delete').click();
      await confirm(page);
      await expect(row).toHaveCount(0);
    }

    await expect(tplRow(page)).toHaveCount(5);
  });

  test('previews and creates an MJML template and rejects invalid placeholder edits', async ({ page }) => {
    const name = 'MJML newsletter';
    const placeholder = '{{ template "content" . }}';
    const header = '<mj-section><mj-column><mj-text>Newsletter header</mj-text></mj-column></mj-section>';
    const body = `<mjml><mj-body>${header}${placeholder}</mj-body></mjml>`;
    await page.goto(`${TEMPLATES}/new`);
    await page.locator('input[name=name]').fill(name);
    const editor = page.locator('code-editor .cm-content');
    await editor.fill(body);
    await page.getByTestId('btn-preview').click();
    const preview = page.frameLocator('.preview-modal iframe').locator('body');
    await expect(preview).toContainText(/Newsletter header[\s\S]*Hi there/);
    await expect(preview.locator('mjml, mj-section')).toHaveCount(0);
    await page.locator('.preview-modal').getByRole('button', { name: 'Close' }).click();
    await page.getByTestId('btn-save').click();
    await expect(tplRow(page, name)).toBeVisible();

    const id = (await templateIDs(page))[name];
    await page.goto(`${TEMPLATES}/${id}`);
    await expect(page.locator('code-editor')).toHaveJSProperty('value', body);
    for (const invalid of [placeholder.repeat(2), `<mj-raw>${placeholder}</mj-raw>`]) {
      await editor.fill(body.replace(placeholder, invalid));
      const update = page.waitForResponse(`**/api/templates/${id}`);
      await page.getByTestId('btn-save').click();
      expect((await update).status()).toBe(400);
      await expect(page.locator('output[data-variant="danger"]').last()).toContainText('MJML');
    }
    await page.reload();
    await expect(page.locator('code-editor')).toHaveJSProperty('value', body);
  });
});
