import { readFile } from 'node:fs/promises';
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
let eInvoice = '';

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

test('saves the details of the seller', async () => {
  await page.goto('/settings');
  await page.locator('#companyName').fill('Seller Ltd');
  await page.locator('#companyVat').fill('BG 123456789');
  await page.locator('#companyRegistration').fill('123456789');
  await page.locator('#companyStreet').fill('1 Vitosha Blvd');
  await page.locator('#companyCity').fill('Sofia');
  await page.locator('#companyPostalCode').fill('1000');
  await page.locator('#companyCountry').fill('Bulgaria');
  await page.locator('#companyIban').fill('BG80 BNBG 9661 1020 3456 78');
  await page.getByRole('button', { name: 'Save Company Details' }).click();
  await expect(page.locator('#companyVat')).toHaveValue('BG123456789');
  await expect(page.locator('#companyCountry')).toHaveValue('BG');
});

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
  await expect(main(page)).toContainText('€102.00');

  await main(page).getByRole('button', { name: /confirm/i }).click();
  await main(page).getByRole('button', { name: /process/i }).click();
  await main(page).getByRole('button', { name: /ship/i }).click();
  await page.locator('#tracking').fill('TRACK-1');
  await page.getByRole('dialog').getByRole('button', { name: /ship/i }).click();
  await main(page).getByRole('button', { name: /deliver/i }).click();
  await main(page).getByRole('button', { name: 'Create Invoice' }).click();
  await expect(page).toHaveURL(/\/invoices\/[0-9a-f-]{36}$/);
  await expect(main(page)).toContainText('€102.00');
});

test('adds the VAT and sends the invoice', async () => {
  await expect(main(page)).toContainText(/DRAFT-\d+/);
  await main(page).getByRole('button', { name: 'Edit' }).click();
  await expect(main(page).getByLabel('Why no VAT?')).toBeVisible();
  await main(page).locator('td.col-tax input').fill('20');
  await expect(main(page).getByLabel('Why no VAT?')).toHaveCount(0);
  await choose('#currency', 'USD');
  await expect(page.locator('#exchangeRate')).toBeVisible();
  await choose('#currency', 'EUR');
  await expect(page.locator('#exchangeRate')).toHaveCount(0); // VAT is reported in euro
  await main(page).getByRole('button', { name: 'Save Changes' }).first().click();
  await expect(main(page)).toContainText('€122.40');
  await main(page).getByRole('button', { name: /^send/i }).click();
  await expect(main(page)).toContainText('VAT number BG123456789');
  const download = page.waitForEvent('download');
  await main(page).getByRole('button', { name: 'Download E-Invoice' }).click();
  const file = await download;
  expect(file.suggestedFilename()).toMatch(/^INV-[\d-]+\.xml$/);
  eInvoice = (await readFile(await file.path())).toString();
});

test('takes the payment and shows it on the dashboard', async () => {
  const address = page.url();
  const invoice = (await main(page).textContent())!.match(/INV-[\d-]+/)![0];
  await main(page).getByRole('button', { name: /record payment/i }).click();
  await page.getByRole('dialog').getByRole('button', { name: /record/i }).click();
  await expect(main(page)).toContainText(/paid/i);
  await expect(main(page).getByRole('button', { name: /record payment/i })).toHaveCount(0);

  await page.goto('/dashboard');
  await expect(main(page)).toContainText(`Invoice ${invoice} sent`);
  await page.goto('/products');
  await expect(main(page).locator('tr', { hasText: product })).toContainText('16');
  await page.goto('/payments');
  await expect(main(page)).toContainText('€122.40');
  await page.goto(address);
});

test('credits part of the invoice', async () => {
  await main(page).getByRole('button', { name: 'Create Credit Note' }).click();
  await page.locator('#creditReason').fill('One was damaged');
  await page.getByRole('dialog').locator('input[type="number"]').fill('1');
  await page.getByRole('dialog').getByRole('button', { name: 'Create Credit Note' }).click();
  await expect(main(page).locator('h1')).toContainText(/CN-\d{4}-\d+/);
  await expect(main(page)).toContainText('€30.60');
  await main(page).getByRole('link', { name: /^INV-/ }).click();
  await expect(main(page).locator('h1')).toContainText('INV-');
  await expect(main(page)).toContainText('−€30.60');
});

test('receives an e-invoice, approves and pays it', async () => {
  // The supplier is new in every run
  const vat = `RO${Date.now().toString().slice(-9)}`;
  await page.goto('/bills');
  await page.getByLabel('E-invoice file').setInputFiles({
    name: 'bill.xml', mimeType: 'application/xml',
    buffer: Buffer.from(eInvoice.replace('BG123456789</cbc:CompanyID>', `${vat}</cbc:CompanyID>`).replace('Seller Ltd', `Supplier ${run}`))
  });
  await expect(main(page).locator('h1')).toContainText('Bill INV-');
  await expect(main(page)).toContainText('first bill with a bank account');
  await main(page).getByRole('button', { name: 'Approve' }).click();
  await page.locator('#confirmWarnings').check();
  await page.getByRole('dialog').getByRole('button', { name: 'Approve Bill' }).click();
  await expect(main(page)).toContainText('all VAT deductible');
  await main(page).getByRole('button', { name: 'Mark as Paid' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Save Payment' }).click();
  await expect(main(page).locator('h1')).toContainText('paid');
  await page.goto('/bills/vat-ledger');
  await expect(main(page).locator('tr', { hasText: vat })).toContainText('20.40');
});

test('enters a supplier and a bill by hand', async () => {
  await page.goto('/suppliers/new');
  await page.locator('#supplierName').fill(`Farm ${run}`);
  await page.locator('#supplierIban').fill('BG80 BNBG 9661 1020 3456 78');
  await page.getByRole('button', { name: 'Save Supplier' }).click();
  await main(page).getByRole('button', { name: 'New Bill' }).click();
  await expect(page.locator('#billIban')).toHaveValue('BG80BNBG96611020345678');
  await page.locator('#billNumber').fill('77');
  await main(page).getByLabel('Net amount').fill('50');
  await expect(main(page)).toContainText('€60.00');
  await main(page).getByRole('button', { name: 'Save Bill' }).click();
  await expect(main(page).locator('h1')).toContainText('Bill 77');
  await main(page).getByRole('button', { name: 'Edit' }).click();
  await main(page).getByLabel('Net amount').fill('100');
  await main(page).getByRole('button', { name: 'Save Bill' }).click();
  await expect(main(page)).toContainText('€120.00');
  await main(page).getByRole('button', { name: 'Reject' }).click();
  await page.locator('#rejectReason').fill('Wrong price');
  await page.getByRole('dialog').getByRole('button', { name: 'Reject Bill' }).click();
  await expect(main(page)).toContainText('Wrong price');
});

test('tracks time in two positions, approves and invoices it', async () => {
  test.setTimeout(60_000);
  await page.goto('/time/positions');
  for (const [name, rate] of [[`Developer ${run}`, '60'], [`Lead ${run}`, '90']]) {
    await page.locator('#positionName').fill(name);
    await page.locator('#positionRate').fill(rate);
    await main(page).getByRole('button', { name: 'Add Position' }).click();
    await expect(main(page).getByRole('listitem').filter({ hasText: name })).toBeVisible();
  }

  await page.goto('/time/projects/new');
  await page.locator('#projectName').fill(`Website ${run}`);
  await choose('#projectClient', client);
  await main(page).getByRole('button', { name: '+ Add Member' }).click();
  for (const [index, position] of [`Developer ${run}`, `Lead ${run}`].entries()) {
    await page.locator(`#member-${index}`).selectOption({ index: 1 });
    await page.locator(`#position-${index}`).selectOption({ label: position });
  }
  await expect(page.locator('#rate-1')).toHaveValue('90');
  await main(page).getByRole('button', { name: 'Save Project' }).click();
  await expect(main(page).locator('h1')).toContainText(`Website ${run}`);
  const project = page.url();

  await page.goto('/time');
  await choose('#timerPlace', `Website ${run}.*Developer`);
  await page.locator('#timerDescription').fill('Login page');
  await main(page).getByRole('button', { name: 'Start Timer' }).click();
  await expect(page.getByRole('timer')).toHaveText('0:00:02');
  await page.reload();
  await main(page).getByRole('button', { name: 'Stop' }).click();
  await expect(main(page)).toContainText('Login page');

  const today = main(page).locator(`section[data-date="${new Date().toLocaleDateString('sv-SE')}"]`);
  await today.getByRole('button', { name: /^Add time/ }).click();
  await choose('#entryPlace', `Website ${run}.*Lead`);
  await page.locator('#entryTime').fill('1:30');
  await page.locator('#entryDescription').fill('Planning');
  await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click();
  await expect(today).toContainText('1:31');
  await main(page).getByRole('button', { name: 'Submit Week' }).click();
  await expect(today).toContainText('Submitted');

  await page.goto('/time/approvals');
  await expect(main(page)).toContainText('Planning');
  await main(page).getByRole('checkbox', { name: 'Select all' }).check();
  await main(page).getByRole('button', { name: 'Approve', exact: true }).click();
  await expect(main(page)).toContainText('No time entries found');

  await page.goto('/time/reports');
  await expect(main(page)).toContainText('€136.00');
  await main(page).getByRole('button', { name: /^▸/ }).first().click();
  await expect(main(page).getByRole('cell', { name: `Lead ${run}`, exact: true })).toHaveCount(2);

  await page.goto('/time/billing');
  await main(page).getByRole('checkbox', { name: `Website ${run}` }).check();
  await page.locator('#taxRate').fill('20');
  await page.locator('#taxRate').blur();
  await expect(main(page)).toContainText('Total €163.44');
  await main(page).getByRole('button', { name: 'Create Draft Invoice' }).click();
  await expect(page).toHaveURL(/\/invoices\/[0-9a-f-]{36}$/);
  await expect(main(page)).toContainText('€163.44');
  await expect(main(page)).toContainText(`Website ${run}: Lead ${run}`);

  // The project brings together its invoices, orders and bills
  await page.getByTestId('project-link').getByRole('link', { name: `Website ${run}` }).click();
  await expect(page).toHaveURL(project);
  await expect(main(page)).toContainText('and €136.20 in drafts');

  await main(page).getByRole('button', { name: 'New Order' }).click();
  await expect(page.locator('#client')).toContainText(client);
  await page.locator('#product-name-0').fill('Licence');
  await page.locator('#price-0').fill('500');
  await main(page).getByRole('button', { name: 'Create Order' }).click();
  await expect(page.getByTestId('project-link')).toContainText(`Website ${run}`);

  await page.goto(project);
  await main(page).getByRole('button', { name: 'New Supplier Bill' }).click();
  await choose('#supplier', `Farm ${run}`);
  await page.locator('#billNumber').fill('P-1');
  await main(page).getByLabel('Net amount').fill('30');
  await main(page).getByRole('button', { name: 'Save Bill' }).click();
  await expect(page.getByTestId('project-link')).toContainText(`Website ${run}`);

  await page.goto(project);
  await expect(main(page)).toContainText('€500.00');
  await expect(main(page).getByRole('link', { name: 'P-1' })).toBeVisible();
});

test('makes a project from an order and changes its link', async () => {
  await page.goto('/orders/new');
  await choose('#client', client);
  await page.locator('#product-name-0').fill(`Shop ${run}`);
  await page.locator('#price-0').fill('900');
  await main(page).getByRole('button', { name: 'Create Order' }).click();
  await main(page).getByRole('button', { name: 'Create Project' }).click();
  await expect(page.locator('#projectName')).toHaveValue(`Shop ${run}`);
  await expect(page.locator('#projectClient')).toContainText(client);
  await main(page).getByRole('button', { name: 'Save Project' }).click();
  await expect(main(page)).toContainText('Fixed price');
  await main(page).getByRole('link', { name: /^ORD/ }).click();
  await page.getByTestId('project-link').getByRole('button', { name: 'Change project' }).click();
  await choose('#linkProject', 'No project');
  await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click();
  await expect(page.getByTestId('project-link')).not.toContainText(`Shop ${run}`);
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
    '/inventory/reservations', '/warehouse', '/orders', '/invoices', '/payments', '/payments/reconcile', '/bills', '/bills/vat-ledger', '/suppliers', '/time', '/time/approvals', '/time/projects', '/time/positions', '/time/billing', '/time/reports', '/documents', '/users', '/users/roles', '/users/permissions', '/settings']) {
    await page.goto(path);
    await expect(main(page).locator('h1, h2').first()).toBeVisible();
    await page.waitForLoadState('networkidle');
    expect(problems.splice(0), path).toEqual([]);
  }
});

test('signs out', async () => {
  await page.locator('.user-profile-dropdown button[aria-haspopup]').first().click();
  await page.getByRole('menuitem', { name: /sign out|log ?out/i }).or(page.getByRole('button', { name: /sign out|log ?out/i })).first().click();
  await expect(page).toHaveURL(/\/login/);
});
