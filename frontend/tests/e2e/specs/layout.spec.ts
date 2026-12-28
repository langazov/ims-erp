import { test, expect, type Page } from '@playwright/test';
import { PAGES, record, signIn, stubApi } from '../setup/stub-api';

// Real names are longer than those of the smoke test, and long text is what gets cut off
Object.assign(record, {
  name: 'Черноморска логистика и спедиция ЕООД', clientName: 'Internationale Handelsgesellschaft München GmbH', email: 'accounts.payable@internationale-handelsgesellschaft.example',
  code: 'WH-SOFIA-CENTRAL-01', sku: 'SKU-2026-000123-BLK-XL', orderNumber: 'ORD-2026-000123', invoiceNumber: 'INV-2026-0000001234', paymentNumber: 'PAY-2026-000987',
  total: 1234567.89, amount: 1234567.89, amountDue: 1234567.89, subtotal: 1234567.89, currency: 'EUR', phone: '+359 888 123 456',
  originalName: 'Framework agreement 2026 signed by both parties (final version).pdf', reference: 'Bank transfer reference 2026/01/15-778899'
});

const SIZES = { wide: [1440, 900], laptop: [1280, 720], tablet: [820, 1180], phone: [390, 844] } as const;

/** What a person cannot see or reach: text and controls outside the window, cut off by a box, or under a floating button. */
function hidden(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const found = new Set<string>();
    const name = (e: Element) => `<${e.tagName.toLowerCase()}> "${(e.textContent || e.getAttribute('aria-label') || e.getAttribute('placeholder') || '').trim().replace(/\s+/g, ' ').slice(0, 50)}"`;
    const width = document.documentElement.clientWidth;
    if (document.documentElement.scrollWidth > width + 1) found.add(`the page is ${document.documentElement.scrollWidth - width}px wider than the window`);
    for (const e of document.querySelectorAll<HTMLElement>('body *')) {
      const own = [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent!.trim());
      const control = e.matches('button, a[href], input:not([type=hidden]), select, textarea');
      if (!own && !control) continue;
      if (!e.checkVisibility({ opacityProperty: true, visibilityProperty: true }) || e.closest('.stacked > thead, svg, option, [aria-hidden=true], .sr-only, [inert]')) continue;
      const r = e.getBoundingClientRect();
      if (r.width < 2 || r.height < 2) continue;
      const style = getComputedStyle(e);
      if (style.overflowX !== 'visible' && e.scrollWidth > e.clientWidth + 1 && !e.matches('input, textarea') && !e.title) found.add(`cut short: ${name(e)}`);
      if (e.matches('input[type=number], input[type=date]') && e.scrollWidth > e.clientWidth + 1) found.add(`field too narrow for its value: ${(e as HTMLInputElement).value}`);
      if (e.matches('input:not([type=checkbox], [type=radio], [type=file]), select') && r.width < 56) found.add(`field too narrow: ${(e as HTMLInputElement).value}`);
      for (const text of e.childNodes) {
        const words = text.nodeType === 3 ? text.textContent!.trim().split(/\s+/).length : Infinity;
        const range = document.createRange();
        range.selectNodeContents(text);
        const lines = [...range.getClientRects()];
        if (lines.length > words && Math.max(...lines.map((l) => l.width)) < 45) found.add(`crushed text: ${name(e)}`);
      }
      let scrolls = e.closest('[data-scrolls]') !== null;
      for (let p = e.parentElement; !scrolls && p && p !== document.body; p = p.parentElement) {
        const s = getComputedStyle(p);
        const box = p.getBoundingClientRect();
        if (/auto|scroll/.test(s.overflowX) && p.scrollWidth > p.clientWidth + 1) {
          if (r.right > box.right + 1) found.add(`needs sideways scrolling: ${name(p).slice(0, 40)}`);
          scrolls = true;
          break;
        }
        if (/hidden|clip/.test(s.overflowX) && r.right > box.right + 1) found.add(`cut off by its box: ${name(e)}`);
        if (/hidden|clip/.test(s.overflowY) && r.bottom > box.bottom + 2) found.add(`cut off below by its box: ${name(e)}`);
        if (s.position === 'fixed') break;
      }
      if (!scrolls && (r.right > width + 1 || r.left < -1)) found.add(`outside the window: ${name(e)}`);
    }
    const fields = [...document.querySelectorAll('input:not([type=checkbox], [type=radio], [type=hidden]), select, textarea')].map((e) => e.getBoundingClientRect()).filter((r) => r.width > 2);
    for (const a of fields) for (const b of fields) if (a !== b && b.left >= a.left && b.left < a.right + 3 && a.top < b.bottom && b.top < a.bottom) found.add(`fields touch at ${Math.round(b.left)}, ${Math.round(b.top)}`);
    return [...found];
  });
}

for (const [size, language] of [['wide', 'en'], ['laptop', 'en'], ['tablet', 'en'], ['phone', 'en'], ['laptop', 'bg'], ['phone', 'bg']] as const) {
  const [width, height] = SIZES[size];
  for (const path of PAGES) {
    test(`${size} ${language} ${path}`, async ({ page }) => {
      await page.setViewportSize({ width, height });
      await stubApi(page);
      await signIn(page);
      await page.addInitScript((chosen) => localStorage.setItem('language', chosen), language);
      await page.goto(path);
      await expect(page.locator('.page-loading')).toHaveCount(0);
      await expect(page.locator('.page-content')).not.toBeEmpty();
      await page.waitForLoadState('networkidle');
      expect(await hidden(page)).toEqual([]);
    });
  }
}

test('the menu of a phone opens, leads to a page and closes', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await stubApi(page);
  await signIn(page);
  await page.goto('/dashboard');
  await expect(page.locator('aside.sidebar')).toBeHidden();
  await page.getByRole('button', { name: 'Open menu' }).click();
  await page.locator('aside.sidebar').getByRole('button', { name: 'Clients' }).click();
  await expect(page).toHaveURL('/clients');
  await expect(page.locator('aside.sidebar')).toBeHidden();
  await page.getByRole('navigation', { name: 'Pages of this section' }).getByRole('link', { name: 'Import' }).click();
  await expect(page).toHaveURL('/clients/import');
});

test('a table that does not fit shows its rows as cards with labels', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await stubApi(page);
  await signIn(page);
  await page.goto('/clients');
  await expect(page.locator('table.stacked td').nth(2)).toHaveAttribute('data-label', 'Email');
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(page.locator('table')).not.toHaveClass(/stacked/);
});

test('a list opens over the dialog it is in', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await stubApi(page);
  await signIn(page);
  await page.goto('/orders/1');
  await page.getByRole('button', { name: 'Change project' }).click();
  await page.getByRole('dialog').locator('[aria-haspopup=listbox]').click();
  const option = page.getByRole('option').last();
  await expect(option).toBeInViewport({ ratio: 1 });
  await option.click();
  await expect(page.getByRole('listbox')).toHaveCount(0);
});
