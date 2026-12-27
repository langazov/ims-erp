import { test, expect, type Page } from '@playwright/test';

// Opens every page against a stubbed API, so it needs no backend.

const PAGES = [
  '/dashboard',
  '/modules',
  '/modules/clients',
  '/clients',
  '/clients/new',
  '/clients/bulk',
  '/clients/import',
  '/clients/merge',
  '/clients/1',
  '/clients/1/edit',
  '/clients/1/addresses',
  '/clients/1/credit',
  '/users',
  '/users/new',
  '/users/roles',
  '/users/permissions',
  '/users/1',
  '/users/1/edit',
  '/products',
  '/products/new',
  '/products/categories',
  '/products/1',
  '/products/1/edit',
  '/products/1/pricing',
  '/products/1/variants',
  '/inventory',
  '/inventory/items',
  '/inventory/items/1',
  '/inventory/adjustments',
  '/inventory/adjustments/new',
  '/inventory/reservations',
  '/inventory/reservations/new',
  '/inventory/transactions',
  '/inventory/cycle-counts',
  '/warehouse',
  '/warehouse/new',
  '/warehouse/1',
  '/warehouse/1/edit',
  '/warehouse/1/locations',
  '/warehouse/1/operations',
  '/warehouse/1/operations/new',
  '/warehouse/1/operations/1',
  '/orders',
  '/orders/new',
  '/orders/1',
  '/invoices',
  '/invoices/new',
  '/invoices/1',
  '/invoices/1/edit',
  '/payments',
  '/payments/new',
  '/payments/reconcile',
  '/payments/payouts',
  '/payments/payouts/1',
  '/payments/disputes',
  '/payments/1',
  '/suppliers',
  '/suppliers/new',
  '/suppliers/1',
  '/bills',
  '/bills/new',
  '/bills/vat-ledger',
  '/bills/1',
  '/bills/1/edit',
  '/time',
  '/time/approvals',
  '/time/projects',
  '/time/projects/new',
  '/time/projects/1',
  '/time/projects/1/edit',
  '/time/positions',
  '/time/billing',
  '/time/reports',
  '/documents',
  '/documents/upload',
  '/documents/search',
  '/documents/1',
  '/settings'
];

const address = { street: '1 Main St', city: 'Sofia', state: '', postalCode: '1000', country: 'BG' };
const now = '2026-01-15T10:00:00Z';

const record = {
  id: '1', tenantId: 't1', code: 'CODE-1', sku: 'SKU-1', name: 'Smoke Record', originalName: 'smoke.pdf',
  description: '', category: 'finished_good', email: 'smoke@example.com', phone: '', status: 'active', type: 'main',
  role: 'admin', avatar: null, lastLogin: now, creditLimit: 1000, currentBalance: 0, price: 10, cost: 5,
  billingAddress: address, shippingAddresses: [], shippingAddress: address, address, tags: [], images: [], items: [],
  lineItems: [], payments: [], stockQuantity: 5, lowStockThreshold: 1, unit: 'pcs', productId: '1', productName: 'P',
  warehouseId: '1', warehouseName: 'W', quantity: 5, reservedQuantity: 0, availableQuantity: 5, location: 'A1',
  lastCountDate: null, capacity: 10, utilizedCapacity: 1, locationCount: 0, orderNumber: 'ORD-1', clientId: '1',
  clientName: 'C', invoiceNumber: 'INV-1', invoiceId: '1', paymentNumber: 'PAY-1', subtotal: 10, tax: 0,
  total: 10, amount: 10, amountPaid: 0, amountDue: 10, currency: 'USD', method: 'card', notes: '',
  mimeType: 'application/pdf', size: 1, url: '', thumbnailUrl: null, ocrText: null, entityType: null, entityId: null,
  projects: [{ id: '1', name: 'P' }], projectId: '1', projectName: 'P', number: 'B-1', supplierId: '1', source: 'manual', payable: 10, warnings: ['Check it'], seller: { name: 'S', vatNumber: '', address }, iban: '', vatPeriod: '', vatCredit: '',
  uploadedBy: 'U', movementType: 'receipt', reference: 'REC-1', toWarehouseId: null, createdByName: 'U', operationCount: 0, sortOrder: 0, salePrice: null, trackStock: true, permissions: ['*'], userCount: 1, isSystem: true, unitCost: 5, totalValue: 25, module: 'order', action: 'created', entityName: 'ORD-1', detail: '', userEmail: 'u@example.com', zone: '', aisle: '', rack: '', bin: '', isActive: true, variants: [], slug: 'code-1', parentId: null, terms: '', taxRate: 0, refundedAmount: 0, lostAmount: 2, disputeStatus: 'needs_response', refunds: [{ id: '1', amount: 1, reason: 'Returned', status: 'failed', problem: 'lost', createdAt: '2026-01-01T00:00:00Z' }], fee: 1, netAmount: 9, settlementCurrency: 'EUR', exchangeRate: 0, payoutId: '1', stripeUrl: 'https://dashboard.stripe.com/', submitted: false, payUrl: 'http://localhost:5173/pay/abc', canPayOnline: true, paidAt: now, ocrConfidence: 0, processingNote: '', issueDate: now, dueDate: now, createdAt: now, updatedAt: now
};

const payout = { id: '1', stripeId: 'po_1', amount: 8, currency: 'EUR', status: 'paid', automatic: true, problem: '', arrivesAt: now, itemized: true, payments: 10, refunds: 0, disputes: 0, fees: 2, other: 0, difference: 0, createdAt: now };

const today = new Date().toLocaleDateString('sv-SE');
const project = { id: '1', name: 'P', clientId: '1', clientName: 'C', description: '', status: 'active', currency: 'EUR', purchaseOrder: '', billing: 'hourly', members: [{ userId: '1', userName: 'U', positionId: '1', positionName: 'P', rate: 5 }] };
const timeEntry = { projectId: '1', projectName: 'P', userId: '1', userName: 'U', positionId: '1', positionName: 'P', date: today, minutes: 90, description: '', billable: false, rejectReason: 'C', invoiced: false };
const totals = { minutes: 90, billableMinutes: 60, approvedMinutes: 60, invoicedMinutes: 0, value: { EUR: 50 }, invoiced: { EUR: 0 } };

const projectRecord = { id: '1', number: 'N-1', status: 'pending', date: '2026-01-01T00:00:00Z', currency: 'EUR', amount: 5 };

async function signIn(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const user = {
      id: '1', tenantId: 't1', email: 'admin@example.com', firstName: 'Ada', lastName: 'Min',
      role: 'admin', tenantRole: 'admin', permissions: ['*'], status: 'active'
    };
    const tokens = { accessToken: 'test', refreshToken: 'test', tokenType: 'Bearer' };
    localStorage.setItem('auth_state', JSON.stringify({ user, tokens, sessionId: 's1', isAuthenticated: true }));
  });
}

async function stubApi(page: Page): Promise<void> {
  const headers = {
    'access-control-allow-origin': 'http://localhost:5173',
    'access-control-allow-credentials': 'true',
    'access-control-allow-headers': 'content-type,authorization',
    'access-control-allow-methods': '*'
  };
  await page.route(/\/api\/(v1\/)?/, async (route) => {
    const request = route.request();
    if (request.resourceType() === 'script') return route.fallback();
    if (request.method() === 'OPTIONS') return route.fulfill({ status: 204, headers });
    const path = new URL(request.url()).pathname.replace(/^\/api\/(v1\/)?/, '');
    const parts = path.split('/').filter(Boolean);

    let json: unknown = { data: [record], total: 1, page: 1, pageSize: 20, totalPages: 1 };
    if (path === 'roles/permissions') json = { modules: ['client', 'user'], actions: ['read', 'write', 'delete'] };
    else if (/^(warehouses\/1\/(locations|operations)|analytics\/(top-clients|payment-methods)|search|notifications|products\/categories|products\/1\/variants|inventory\/low-stock)$/.test(path)) json = [];
    else if (path === 'invoices/company') json = { ...record, vatNumber: '', registrationNumber: '', iban: '', bic: '', electronicAddress: '', numbering: 'yearly', currency: 'EUR', onlinePayments: true, paymentLinksOff: false };
    else if (path === 'payments/stripe/status') json = { connected: true, live: false, webhook: false, lastEventAt: now, lastSyncAt: null, lastSyncError: 'Stripe is not available, try again later', waitingEvents: 0, failedEvents: 1, openDisputes: 1 };
    else if (path === 'payments/stripe/events') json = { data: [{ id: 'evt_1', type: 'payout.paid', error: 'internal error', status: 'failed', createdAt: now }], total: 1, page: 1, pageSize: 20, totalPages: 1 };
    else if (path === 'payments/stripe/fees') json = [{ month: '2026-01', currency: 'EUR', total: 1.5 }];
    else if (path === 'payments/stripe/disputes') json = { data: [{ ...record, paymentId: '1', reason: 'fraudulent', status: 'needs_response', needsReply: true, replyBy: now, fee: 20, feeCurrency: 'EUR' }], total: 1, page: 1, pageSize: 20, totalPages: 1 };
    else if (path === 'payments/stripe/payouts') json = { data: [payout], total: 1, page: 1, pageSize: 20, totalPages: 1 };
    else if (path === 'payments/stripe/payouts/1') json = { ...payout, lines: [{ id: 'txn_1', kind: 'payment', description: '', paymentId: '1', paymentNumber: 'PAY-1', amount: 10, fee: 1, net: 9, currency: 'EUR', createdAt: now }, { id: 'txn_2', kind: 'fee', description: 'Stripe', paymentId: null, paymentNumber: '', amount: -1, fee: 0, net: -1, currency: 'EUR', createdAt: now }] };
    else if (path === 'bills/vat-ledger') json = { period: '2026-01', currency: 'EUR', entries: [], total: { fullBase: 0, fullVat: 0, partialBase: 0, partialVat: 0, noCreditBase: 0, noCreditVat: 0, selfAssessedBase: 0 } };
    else if (path === 'time/timer') return route.fulfill({ status: 204, headers });
    else if (path === 'time/people' || path === 'time/positions') json = [{ id: '1', name: 'P', rate: 5 }];
    else if (path === 'time/projects') json = { data: [project], total: 1, page: 1, pageSize: 20, totalPages: 1 };
    else if (path === 'time/projects/1') json = project;
    else if (path === 'time/projects/1/summary') json = { time: totals, orders: [projectRecord], invoices: [{ ...projectRecord, status: 'draft' }, { ...projectRecord, id: '2', type: 'credit_note', status: 'issued', amount: -5 }], bills: [{ ...projectRecord, status: 'approved' }], ordered: { USD: 5 }, invoiced: { EUR: 5 }, drafts: { EUR: 5 }, unbilled: { EUR: 5 }, costs: { EUR: 5 }, balance: { EUR: 0 } };
    else if (path === 'time/entries') json = { data: ['draft', 'submitted', 'approved', 'rejected'].map((status) => ({ ...timeEntry, id: status, status })), total: 4, page: 1, pageSize: 20, totalPages: 1 };
    else if (path === 'time/unbilled') json = { projects: [{ ...project, minutes: 90, pendingMinutes: 30, value: 10 }], releasable: [{ id: '1', number: 'INV-1', minutes: 60 }, { id: '2', number: '', minutes: 60 }] };
    else if (path === 'time/report') json = { total: totals, developers: [{ ...totals, id: '1', name: 'U', days: 1, projects: [], positions: [] }], projects: [{ ...totals, id: '1', name: 'P' }], positions: [], days: [{ date: today, minutes: 90, billableMinutes: 60 }] };
    else if (path === 'roles') json = [record];
    else if (path === 'analytics/revenue') json = { current: [{ date: '2026-01-01', value: 5 }], previous: [], period: 'monthly' };
    else if (path === 'analytics/sales') json = { orders: [{ date: '2026-01-01', created: 1, delivered: 0 }], products: [], categories: [], stock: { available: 1, low: 0, out: 0 } };
    else if (path === 'analytics/dashboard') json = { revenueToday: 123, revenueThisMonth: 456, revenueGrowthPct: 5, activeOrders: 1, overdueInvoices: 0, lowStockItems: 0 };
    else if (parts[0] === 'analytics' || parts.includes('stats') || parts.includes('report')) json = {};
    else if (path === 'inventory/reports/stock') json = { items: [record] };
    else if (parts.at(-1) === '1') json = record;
    await route.fulfill({ json, headers });
  });
}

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
            user: { id: '1', email: 'a@example.com', firstName: 'A', lastName: 'B', role: 'admin', permissions: [] },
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
  `${JSON.stringify(record)} ERP System Ada Min Smoke Record IMS Team Stripe STRIPE payout paid Peppol English SKU PDF CSV TSV XML IBAN BIC EUR USD INV PROD Word Excel PowerPoint Enter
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
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible();
  await page.getByRole('button', { name: 'Български' }).click();
  await expect(page.getByRole('button', { name: 'Вход', exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('button', { name: 'Вход', exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'English' }).click();
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible();
});
