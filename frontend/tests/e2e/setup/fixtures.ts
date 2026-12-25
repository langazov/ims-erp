import { test as base, expect } from '@playwright/test';
import { ClientsPage } from '../pages/ClientsPage';
import { ModulesPage } from '../pages/ModulesPage';

interface Fixtures {
  clientsPage: ClientsPage;
  modulesPage: ModulesPage;
}

type State = Exclude<Parameters<import('@playwright/test').Browser['newContext']>[0], undefined>['storageState'];

/**
 * Tests against the real services. `page` is signed in as the seeded administrator.
 * Each worker signs in once, because the number of sign-ins per account is limited.
 */
export const test = base.extend<Fixtures, { signedIn: State }>({
  signedIn: [
    async ({ browser }, use) => {
      const page = await browser.newPage({ baseURL: 'http://localhost:5173' });
      await page.goto('/login');
      await page.locator('input[type="email"]').fill(process.env.E2E_EMAIL ?? 'admin@erp.local');
      await page.locator('input[type="password"]').fill(process.env.E2E_PASSWORD ?? 'Admin123!');
      await page.locator('button[type="submit"]').click();
      await expect(page).toHaveURL('/dashboard');
      const state = await page.context().storageState();
      await page.close();
      await use(state);
    },
    { scope: 'worker' }
  ],
  storageState: async ({ signedIn }, use) => use(signedIn),
  clientsPage: async ({ page }, use) => use(new ClientsPage(page)),
  modulesPage: async ({ page }, use) => use(new ModulesPage(page))
});

export { expect };
