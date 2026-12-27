import { expect, test, type Page } from '@playwright/test';
import groups from '../../../../internal/auth/groups.json' with { type: 'json' };
import { PAGES, signIn, stubApi } from '../setup/stub-api';

// Every group opens every page. A page is either refused as a whole, or it works without
// a single request that the server would refuse.

const REFUSED = 'You do not have access to this page';
const permissionsOf = (scopes: string[]) => scopes.map((scope) => (scope === 'erp:admin' ? '*' : scope.slice(4)));

class Visitor {
  private pending = 0;
  private readonly refused = new Map<string, Set<string>>();
  /** What is being tried, for the report */
  current = '';

  constructor(private readonly page: Page) {
    const api = (url: string) => new URL(url).pathname.startsWith('/api/');
    page.on('request', (request) => (this.pending += api(request.url()) ? 1 : 0));
    for (const event of ['requestfinished', 'requestfailed'] as const) page.on(event as 'requestfinished', (request) => (this.pending -= api(request.url()) ? 1 : 0));
  }

  async start(permissions: string[]): Promise<void> {
    await stubApi(this.page, { permissions, report: (request) => this.note(request) });
    await signIn(this.page, permissions);
    await this.page.goto('/settings');
    await this.settled();
  }

  note(text: string): void {
    this.refused.set(this.current, (this.refused.get(this.current) ?? new Set()).add(text));
  }

  /** Waits until the page is shown and has stopped asking for data. */
  async settled(): Promise<void> {
    await expect(this.page.locator('aside.sidebar')).toBeVisible();
    await expect(this.page.locator('.page-loading')).toHaveCount(0);
    for (let quiet = 0; quiet < 3; quiet = this.pending > 0 ? 0 : quiet + 1) await this.page.waitForTimeout(25);
  }

  /** Opens a page without loading the application again, and reports whether it may be opened. */
  async open(path: string): Promise<boolean> {
    for (const next of ['/modules', path]) {
      await this.page.evaluate((to) => {
        history.pushState(null, '', to);
        dispatchEvent(new PopStateEvent('popstate'));
      }, next);
      await this.settled();
    }
    return !(await this.refusedPage());
  }

  async refusedPage(): Promise<boolean> {
    return (await this.page.getByText(REFUSED).count()) > 0;
  }

  report(): Record<string, string[]> {
    return Object.fromEntries([...this.refused].map(([what, requests]) => [what, [...requests]]));
  }
}

for (const [group, { scopes }] of Object.entries(groups)) {
  test(`${group}: pages, menu and links`, async ({ page }) => {
    test.setTimeout(120_000);
    const visitor = new Visitor(page);
    await visitor.start(permissionsOf(scopes));
    let opened = 0;
    const targets = new Map<string, string>();
    for (const path of PAGES) {
      visitor.current = path;
      if (!(await visitor.open(path))) continue;
      opened++;
      for (const href of await page.locator('.page-content a[href^="/"]').evaluateAll((links) => links.map((link) => link.getAttribute('href')!))) targets.set(href, path);
    }
    for (const name of await page.locator('aside.sidebar .nav-button').evaluateAll((buttons) => buttons.map((button) => button.getAttribute('title')!))) {
      visitor.current = `menu: ${name}`;
      await page.locator('aside.sidebar .nav-button').and(page.getByTitle(name, { exact: true })).click();
      await visitor.settled();
      if (await visitor.refusedPage()) visitor.note('refused');
    }
    for (const [target, from] of targets) {
      visitor.current = `link on ${from} to ${target}`;
      if (!(await visitor.open(target))) visitor.note('refused');
    }
    expect(opened).toBeGreaterThan(3);
    expect(visitor.report()).toEqual({});
  });

  // Three parts, so that they run at the same time
  for (const part of [0, 1, 2]) {
    test(`${group}: buttons, part ${part + 1}`, async ({ page }) => {
      test.setTimeout(180_000);
      const visitor = new Visitor(page);
      await visitor.start(permissionsOf(scopes));
      page.on('dialog', (dialog) => void dialog.accept());
      let clicked = 0;
      for (const path of PAGES.filter((_, i) => i % 3 === part)) {
        visitor.current = path;
        if (!(await visitor.open(path))) continue;
        const buttons = page.locator('.page-content button:enabled:visible');
        const labels = new Set((await buttons.allInnerTexts()).map((text) => text.trim()).filter(Boolean));
        for (const label of labels) {
          visitor.current = `${path}: ${label}`;
          const button = buttons.filter({ hasText: label }).first();
          if (!(await button.count())) continue;
          await button.click({ timeout: 1000 }).catch(() => undefined); // it can be gone by now
          clicked++;
          const confirm = page.getByRole('dialog').locator('button:enabled:visible').last();
          if (await confirm.count()) await confirm.click({ timeout: 1000 }).catch(() => undefined);
          await visitor.settled();
          if (await visitor.refusedPage()) visitor.note('opens a refused page');
          await visitor.open(path);
        }
      }
      expect(clicked).toBeGreaterThan(3);
      expect(visitor.report()).toEqual({});
    });
  }
}
