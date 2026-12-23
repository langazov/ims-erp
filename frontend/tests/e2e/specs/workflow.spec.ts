import { expect, test, type Page } from '@playwright/test';

// The main workflow against the real services, without stubs. Start them and seed the
// administrator first, see DEVELOPMENT.md. Every run adds records with a new suffix.
const EMAIL = process.env.E2E_EMAIL ?? 'admin@erp.local';
const PASSWORD = process.env.E2E_PASSWORD ?? 'Admin123!';
const run = Date.now().toString(36).toUpperCase();
const client = `Client ${run}`;
const product = `Product ${run}`;
const main = (page: Page) => page.locator('main');

let page: Page;

async function choose(select: string, option: string) {
  await page.locator(select).click();
  await page.getByRole('option', { name: new RegExp(option) }).click();
}

test.describe.configure({ mode: 'serial' });

const problems: string[] = [];

test.beforeAll(async ({ browser }) => {
  page = await browser.newPage();
  page.setDefaultTimeout(10_000);
  page.on('pageerror', (error) => problems.push(error.message));
  page.on('response', (response) => {
    if (response.status() >= 400) problems.push(`${response.status()} ${response.request().method()} ${response.url()}`);
  });
  await page.goto('/login');
  await page.locator('input[type="email"]').fill(EMAIL);
  await page.locator('input[type="password"]').fill(PASSWORD);
  await page.locator('button[type="submit"]').click();
  await expect(page).toHaveURL('/dashboard');
});

test.afterEach(() => {
  expect(problems.splice(0)).toEqual([]);
});

test.afterAll(() => page.close());

test('creates a client, a product and a warehouse', async () => {
  await page.goto('/clients/new');
  await page.locator('#name').fill(client);
  await page.locator('#email').fill(`${run.toLowerCase()}@example.com`);
  await page.locator('#phone').fill('+359888123456');
  await page.locator('#creditLimit').fill('1000');
  await page.locator('#billingStreet').fill('1 Main St');
  await page.locator('#billingCity').fill('Sofia');
  await page.locator('#billingState').fill('Sofia');
  await page.locator('#billingPostalCode').fill('1000');
  await page.locator('#billingCountry').fill('Bulgaria');
  await page.locator('button[type="submit"]').click();
  await expect(main(page)).toContainText(client);
  await expect(page).not.toHaveURL(/new$/);

  await page.goto('/products/new');
  await page.locator('#sku').fill(`SKU-${run}`);
  await page.locator('#name').fill(product);
  await page.locator('#price').fill('25.50');
  await page.locator('#cost').fill('10');
  await page.locator('#qty').fill('20');
  await page.getByRole('button', { name: 'Create Product' }).click();
  await expect(page).not.toHaveURL(/new$/);
  await expect(main(page)).toContainText(product);

  await page.goto('/warehouse/new');
  await page.locator('#code').fill(`W${run}`);
  await page.locator('#name').fill(`Warehouse ${run}`);
  await page.locator('#capacity').fill('500');
  await page.locator('#street').fill('2 Dock Rd');
  await page.locator('#city').fill('Varna');
  await page.locator('#state').fill('Varna');
  await page.locator('#postalCode').fill('9000');
  await page.locator('#country').fill('Bulgaria');
  await page.locator('button[type="submit"]').click();
  await expect(page).not.toHaveURL(/new$/);
  await expect(main(page)).toContainText(`Warehouse ${run}`);
});

test('takes an order through delivery and invoices it', async () => {
  await page.goto('/orders/new');
  await choose('#client', client);
  await choose('#product-0', product);
  await page.locator('#qty-0').fill('4');
  await page.getByRole('button', { name: /create order/i }).click();
  await expect(page).toHaveURL(/\/orders\/[0-9a-f-]{36}$/);
  await expect(main(page)).toContainText('$102.00');

  await main(page).getByRole('button', { name: /confirm/i }).click();
  await main(page).getByRole('button', { name: /process/i }).click();
  await main(page).getByRole('button', { name: /ship/i }).click();
  await page.locator('#tracking').fill('TRACK-1');
  await page.getByRole('dialog').getByRole('button', { name: /ship/i }).click();
  await main(page).getByRole('button', { name: /deliver/i }).click();
  await main(page).getByRole('button', { name: 'Create Invoice' }).click();
  await expect(page).toHaveURL(/\/invoices\/[0-9a-f-]{36}$/);
  await expect(main(page)).toContainText('$102.00');
});

test('sends the invoice, takes the payment and shows it on the dashboard', async () => {
  const invoice = (await main(page).textContent())!.match(/INV-[\d-]+/)![0];
  await main(page).getByRole('button', { name: /^send/i }).click();
  await main(page).getByRole('button', { name: /record payment/i }).click();
  await page.getByRole('dialog').getByRole('button', { name: /record/i }).click();
  await expect(main(page)).toContainText(/paid/i);
  await expect(main(page).getByRole('button', { name: /record payment/i })).toHaveCount(0);

  await page.goto('/dashboard');
  await expect(main(page)).toContainText(`Invoice ${invoice} sent`);
  await page.goto('/products');
  await expect(main(page).locator('tr', { hasText: product })).toContainText('16');
  await page.goto('/payments');
  await expect(main(page)).toContainText('$102.00');
});

test('uploads a document and finds it by its text', async () => {
  await page.goto('/documents/upload');
  await page.locator('input[type="file"]').setInputFiles({
    name: `note-${run}.txt`, mimeType: 'text/plain', buffer: Buffer.from(`Delivery terms for ${run}`)
  });
  await main(page).getByRole('button', { name: 'Document Type' }).click();
  await page.getByRole('option', { name: 'Contract' }).click();
  await main(page).getByRole('button', { name: /^upload/i }).click();
  await expect(page).toHaveURL(/\/documents(\/[0-9a-f-]{36})?$/);
  await page.goto('/documents/search');
  await main(page).locator('input').first().fill(run);
  await page.keyboard.press('Enter');
  await expect(main(page)).toContainText(`note-${run}.txt`);
});

test('every list and detail page loads with real data', async () => {
  test.setTimeout(90_000);
  for (const path of ['/dashboard', '/clients', '/products', '/inventory', '/inventory/items', '/inventory/transactions', '/inventory/adjustments',
    '/inventory/reservations', '/warehouse', '/orders', '/invoices', '/payments', '/payments/reconcile', '/documents', '/users', '/users/roles', '/users/permissions', '/settings']) {
    await page.goto(path);
    await expect(main(page).locator('h1, h2').first()).toBeVisible();
    await page.waitForLoadState('networkidle');
    expect(problems.splice(0), path).toEqual([]);
  }
});

test('signs out', async () => {
  await page.locator('button[aria-haspopup]').last().click();
  await page.getByRole('menuitem', { name: /sign out|log ?out/i }).or(page.getByRole('button', { name: /sign out|log ?out/i })).first().click();
  await expect(page).toHaveURL(/\/login/);
});
