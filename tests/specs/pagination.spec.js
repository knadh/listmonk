import { test, expect } from '@playwright/test';
import { resetDB } from '../helpers.js';

test.beforeAll(async ({ browser }) => {
  await resetDB(browser);
});

for (const path of [
  '/admin/campaigns',
  '/admin/lists',
  '/admin/lists/1',
  '/admin/subscribers',
  '/admin/subscribers/lists/1',
  '/admin/subscribers/bounces',
  '/admin/campaigns/media',
  '/admin/campaigns/media/fragment',
  '/admin/campaigns/analytics?id=1&tab=activity',
]) {
  test(`redirects an out-of-range page to the first page: ${path}`, async ({ page }) => {
    const url = new URL(path, 'http://localhost');
    url.searchParams.set('page', '999999');
    url.searchParams.set('per_page', '20');
    const response = await page.goto(url.pathname + url.search);
    expect(response.status()).toBe(200);
    const redirect = response.request().redirectedFrom();
    expect(redirect).not.toBeNull();
    expect((await redirect.response()).status()).toBe(303);
    const current = new URL(page.url());
    expect(current.pathname).toBe(url.pathname);
    expect(current.searchParams.has('page')).toBe(false);
    url.searchParams.delete('page');
    for (const [key, value] of url.searchParams) {
      expect(current.searchParams.get(key)).toBe(value);
    }
    // A first-page reload must render directly, even if there are no rows.
    const reload = await page.reload();
    expect(reload.status()).toBe(200);
    expect(reload.request().redirectedFrom()).toBeNull();
  });
}
