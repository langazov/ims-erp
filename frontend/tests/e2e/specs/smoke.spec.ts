import { createHash } from 'node:crypto';
import { test, expect, type Page } from '@playwright/test';
import { PAGES, record, signIn, stubApi } from '../setup/stub-api';

// Opens every page against a stubbed API, so it needs no backend.

test.beforeEach(async ({ page }) => {
  await stubApi(page);
});

for (const path of PAGES) {
  test(`renders ${path}`, async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (error) => errors.push(error.message));
    await signIn(page);
    await page.goto(path);
    await expect(page.locator('aside.sidebar')).toBeVisible();
    await expect(page.locator('.page-loading')).toHaveCount(0);
    await expect(page.locator('.page-content')).not.toBeEmpty();
    await expect(page.locator('.error-page')).toHaveCount(0);
    await page.waitForLoadState('networkidle');
    expect(errors).toEqual([]);
  });
}

test('lists show rows returned by the API', async ({ page }) => {
  await signIn(page);
  for (const path of ['/clients', '/products', '/users', '/warehouse', '/orders', '/invoices', '/payments', '/documents', '/inventory/items']) {
    await page.goto(path);
    await expect(page.locator('tbody tr').first(), path).toBeVisible();
    await expect(page.getByText('No data available'), path).toHaveCount(0);
  }
});

for (const [path, button, form] of [
  ['/warehouse', 'Add Warehouse', '/warehouse/new'],
  ['/users', 'Add User', '/users/new'],
  ['/suppliers', 'New Supplier', '/suppliers/new'],
]) {
  test(`${button} opens the form`, async ({ page }) => {
    await signIn(page);
    await page.goto(path);
    await page.getByRole('button', { name: button }).click();
    await expect(page).toHaveURL(form);
    await expect(page.locator('form')).toBeVisible();
  });
}

test('tells why a warehouse cannot be deleted', async ({ page }) => {
  await signIn(page);
  await page.route(/\/warehouses\/1$/, (route) =>
    route.request().method() === 'DELETE'
      ? route.fulfill({ status: 409, json: { message: 'this warehouse has stock' }, headers: { 'access-control-allow-origin': 'http://localhost:5173', 'access-control-allow-credentials': 'true' } })
      : route.fallback()
  );
  await page.goto('/warehouse');
  await page.locator('tbody').getByRole('button', { name: 'Delete' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await expect(page.getByRole('alert')).toContainText('this warehouse has stock');
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('the profile menu shows the signed-in user', async ({ page }) => {
  await signIn(page);
  await page.goto('/dashboard');
  await expect(page.locator('.user-profile-dropdown')).toContainText('Ada Min');
});

test('a client pays an invoice without an account', async ({ page }) => {
  let state = 'open';
  let checks = 0;
  const invoice = () => ({ seller: 'Acme Ltd', invoiceNumber: 'INV-7', currency: 'EUR', total: 100, amountDue: 60, dueDate: '2026-02-01T00:00:00Z', state });
  await page.route(/\/api\/(v1\/)?pay\//, async (route) => {
    if (route.request().method() === 'OPTIONS') return route.fallback();
    const headers = { 'access-control-allow-origin': 'http://localhost:5173', 'access-control-allow-credentials': 'true' };
    const path = route.request().url();
    if (path.includes('/pay/unknown')) return route.fulfill({ status: 404, json: { message: 'this payment link is not valid' }, headers });
    if (path.endsWith('/refresh') && ++checks > 1) state = 'paid';
    await route.fulfill({ json: path.endsWith('/checkout') ? { url: 'http://localhost:5173/pay/abc?done=1' } : invoice(), headers });
  });
  await page.goto('/pay/abc');
  await expect(page.getByTestId('amount-due')).toHaveText('€60.00');
  await expect(page.locator('aside.sidebar')).toHaveCount(0);
  await page.getByRole('button', { name: 'Pay €60.00' }).click();
  await expect(page).toHaveURL(/done=1/);
  await expect(page.getByText('This invoice is paid. Thank you!')).toBeVisible();
  await page.getByRole('button', { name: 'Български' }).click();
  await expect(page.getByText('Фактурата е платена. Благодарим Ви!')).toBeVisible();
  await page.goto('/pay/unknown');
  await expect(page.getByRole('alert')).toContainText('Връзката за плащане не е валидна');
});

test('a bank statement is imported after its warnings are confirmed', async ({ page }) => {
  await signIn(page);
  const sent: string[] = [];
  await page.route('**/bank/import', async (route) => {
    if (route.request().method() === 'OPTIONS') return route.fallback();
    sent.push(route.request().postDataBuffer()!.toString());
    const headers = { 'access-control-allow-origin': 'http://localhost:5173', 'access-control-allow-credentials': 'true' };
    if (sent.length === 1) return route.fulfill({ status: 409, headers, json: { message: 'check and confirm the warnings first: a new account' } });
    return route.fulfill({ headers, json: { added: 1, known: 2 } });
  });
  await page.goto('/bank');
  await page.locator('input[type=file]').setInputFiles({ name: 'march.sta', mimeType: 'text/plain', buffer: Buffer.from(':20:X') });
  await expect(page.getByText('a new account')).toBeVisible();
  await page.getByRole('button', { name: 'Import anyway' }).click();
  await expect(page.getByText('1 new transaction, 2 were already there')).toBeVisible();
  await expect(page.getByText('a new account')).toBeHidden();
  expect(sent.map((body) => /name="confirm"\r\n\r\n(\w+)/.exec(body)?.[1])).toEqual(['false', 'true']);
  expect(sent[1]).toContain(':20:X');
});

test('a bank transaction is matched and the match undone', async ({ page }) => {
  await signIn(page);
  const sent: unknown[] = [];
  let suggestions = 0;
  page.on('request', (request) => { if (request.method() === 'GET' && request.url().includes('/suggestions')) suggestions++; });
  const headers = { 'access-control-allow-origin': 'http://localhost:5173', 'access-control-allow-credentials': 'true' };
  const now = '2026-03-02T00:00:00Z';
  const line = { id: '1', accountId: '1', bookedOn: now, valueOn: now, amount: -10, currency: 'EUR', code: '', reference: '', name: 'C', iban: '', bic: '', text: 'INV-1' };
  const match = { id: 'm2', kind: 'bill', amount: -10, targetId: '1', label: 'B-1', category: '', note: '', automatic: false, by: 'a', at: now };
  await page.route('**/bank/lines/1/matches**', (route) => {
    const method = route.request().method();
    if (method === 'OPTIONS') return route.fallback();
    sent.push(method === 'POST' ? route.request().postDataJSON() : route.request().url().split('/').pop());
    return route.fulfill({ headers, json: method === 'POST' ? { ...line, matches: [match], open: 0, done: true } : { ...line, matches: [], open: -10, done: false } });
  });
  await page.goto('/bank/transactions');
  await page.getByRole('button', { name: 'Match', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByText('Number in the text')).toBeVisible();
  await dialog.getByLabel('Search').fill('abc');
  await expect(dialog.getByText('Bill B-1')).toBeVisible();
  expect(suggestions, 'typing alone does not search').toBe(1);
  await dialog.getByRole('button', { name: 'Match', exact: true }).click();
  await expect(dialog.getByText('This transaction is fully matched.')).toBeVisible();
  await dialog.getByRole('button', { name: 'Undo match' }).click();
  await expect(dialog.getByText('Still open')).toBeVisible();
  expect(sent).toEqual([{ kind: 'bill', targetId: '1' }, 'm2']);
});

test('signed-out visitors go to login', async ({ page }) => {
  await page.goto('/clients');
  await expect(page).toHaveURL('/login');
});

test('signing in opens the dashboard with plugins loaded', async ({ page }) => {
  await page.route(/\/auth\/login/, (route) =>
    route.request().method() === 'OPTIONS'
      ? route.fallback()
      : route.fulfill({
          headers: { 'access-control-allow-origin': 'http://localhost:5173', 'access-control-allow-credentials': 'true' },
          json: {
            user: { id: '1', email: 'a@example.com', firstName: 'A', lastName: 'B', role: 'admin', permissions: ['*'] },
            tokens: { accessToken: 't', refreshToken: 'r', tokenType: 'Bearer' },
            sessionId: 's'
          }
        })
  );
  await page.goto('/login');
  await page.locator('input[type="email"]').fill('a@example.com');
  await page.locator('input[type="password"]').fill('password123');
  await page.locator('button[type="submit"]').click();
  await expect(page).toHaveURL('/dashboard');
  await expect(page.locator('aside.sidebar')).toBeVisible();
});

const cors = { 'access-control-allow-origin': 'http://localhost:5173', 'access-control-allow-credentials': 'true' };

test('signs in with IMS Authy', async ({ page }) => {
  let challenge = '';
  let swapped: { code: string; verifier: string } | undefined;
  await page.route(/\/auth\/authy\/login/, (route) => {
    challenge = new URL(route.request().url()).searchParams.get('challenge') ?? '';
    return route.fulfill({ status: 303, headers: { location: 'http://localhost:5173/login#code=once' } });
  });
  await page.route(/\/auth\/authy\/session/, (route) => {
    if (route.request().method() === 'OPTIONS') return route.fallback();
    swapped = route.request().postDataJSON();
    return route.fulfill({
      headers: cors,
      json: { user: { id: '1', email: 'a@example.com', firstName: 'A', lastName: 'B', role: '', permissions: ['time:read'], authy: true }, tokens: { accessToken: 't', refreshToken: 'r', tokenType: 'Bearer' }, sessionId: 's' }
    });
  });
  await page.goto('/login');
  await page.getByRole('button', { name: 'Sign in with IMS Authy' }).click();
  await expect(page).toHaveURL('/time');
  expect(swapped?.code).toBe('once');
  expect(createHash('sha256').update(swapped?.verifier ?? '').digest('base64url')).toBe(challenge);
  expect(await page.evaluate(() => sessionStorage.length)).toBe(0);
});

test('tells why signing in with IMS Authy failed', async ({ page }) => {
  await page.goto('/login#error=cancelled');
  await expect(page.getByText('Signing in with IMS Authy was cancelled.')).toBeVisible();
  await expect(page).toHaveURL('/login');
});

test('only the emergency administrator has a password when IMS Authy is required', async ({ page }) => {
  await page.route(/\/auth\/options/, (route) => route.fulfill({ headers: cors, json: { local: false, authy: true } }));
  await page.goto('/login');
  await expect(page.getByRole('button', { name: 'Sign in with IMS Authy' })).toBeVisible();
  await expect(page.locator('input')).toHaveCount(0);
  await page.goto('/login?emergency');
  await expect(page.locator('input[type="password"]')).toBeVisible();
  await expect(page.getByText('For the emergency administrator only.')).toBeVisible();
});

test('navigates without reloading, including back', async ({ page }) => {
  await signIn(page);
  await page.goto('/dashboard');
  await expect(page.locator('aside.sidebar')).toBeVisible();
  await page.evaluate(() => ((window as any).sameDocument = true));
  await page.locator('aside.sidebar button[title]', { hasText: /clients/i }).click();
  await expect(page).toHaveURL('/clients');
  await page.goBack();
  await expect(page).toHaveURL('/dashboard');
  expect(await page.evaluate(() => (window as any).sameDocument)).toBe(true);
});

test('unknown URLs show the 404 page', async ({ page }) => {
  await signIn(page);
  await page.goto('/nope');
  await expect(page.locator('.error-code')).toHaveText('404');
});

// Values of the stubs, names and abbreviations that are the same in Bulgarian
const LATIN = new Set(
  `${JSON.stringify(record)} ERP System IMS Authy Sales Ada Min Smoke Record IMS Team Stripe STRIPE payout paid Peppol English SKU PDF CSV TSV XML IBAN BIC EUR USD INV PROD MT940 BNBG Word Excel PowerPoint Enter Ctrl
  active inactive suspended name email phone status creditLimit clients vie example com contact acme Acme Corp NaN`.match(/[A-Za-z]+/g)
);

for (const path of ['/login', '/forgot-password', '/reset-password?token=1', ...PAGES]) {
  test(`is in Bulgarian: ${path}`, async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('language', 'bg'));
    if (PAGES.includes(path)) await signIn(page);
    await page.goto(path);
    await expect(page.locator('html')).toHaveAttribute('lang', 'bg');
    await page.waitForLoadState('networkidle');
    await expect(page.locator('.page-loading')).toHaveCount(0);
    const text = await page.evaluate(() => {
      const attributes = ['placeholder', 'title', 'aria-label', 'alt'];
      const hints = [...document.querySelectorAll('body *')].flatMap((e) => attributes.map((name) => e.getAttribute(name) ?? ''));
      return [document.title, document.body.innerText, ...hints].join('\n');
    });
    expect(text).toMatch(/[а-я]{4}/);
    const lines = text.split('\n').filter((line) => (line.match(/[A-Za-z]{3,}/g) ?? []).some((word) => !LATIN.has(word)));
    expect([...new Set(lines)]).toEqual([]);
  });
}

test('the language can be changed and is remembered', async ({ page }) => {
  await page.goto('/login');
  await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Български' }).click();
  await expect(page.getByRole('button', { name: 'Вход', exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('button', { name: 'Вход', exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'English' }).click();
  await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible();
});
