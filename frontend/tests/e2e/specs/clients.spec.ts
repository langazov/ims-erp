import { expect, test } from '../setup/fixtures';

const unique = () => Math.random().toString(36).slice(2, 10);

test('adds, finds, edits and deletes a client', async ({ page, clientsPage }) => {
  const id = unique();
  await clientsPage.create({ name: `Acme ${id}`, email: `${id}@example.com` });
  await expect(page).not.toHaveURL(/new$/);

  await clientsPage.goto();
  await clientsPage.search(id);
  await expect(clientsPage.rows).toHaveCount(1);
  await clientsPage.rows.first().getByText(`Acme ${id}`).click();
  await expect(page).toHaveURL(/\/clients\/[0-9a-f-]{36}$/);
  await expect(page.locator('main')).toContainText(`${id}@example.com`);

  await page.goto(`${page.url()}/edit`);
  await page.locator('#name').fill(`Renamed ${id}`);
  await clientsPage.submit();
  await expect(page.locator('main')).toContainText(`Renamed ${id}`);

  await clientsPage.goto();
  await clientsPage.search(id);
  page.on('dialog', (dialog) => dialog.accept());
  await clientsPage.rows.first().getByRole('button', { name: 'Delete' }).click();
  await expect(page.locator('main')).toContainText('No clients found');
});

test('shows what is wrong with the form', async ({ page, clientsPage }) => {
  await page.goto('/clients/new');
  await clientsPage.submit();
  await expect(page.locator('#name:invalid')).toBeFocused(); // the browser names the first wrong field
  await page.locator('#name').fill('Acme');
  await page.locator('#email').fill('nobody@nowhere');
  await clientsPage.submit();
  await expect(page.locator('main')).toContainText('Invalid email format');
  await expect(page).toHaveURL(/new$/);
});

test('filters by status', async ({ page, clientsPage }) => {
  const id = unique();
  await clientsPage.create({ name: `Active ${id}`, email: `${id}@example.com` });
  await expect(page).not.toHaveURL(/new$/);
  await clientsPage.goto();
  await clientsPage.search(id);
  await clientsPage.filterByStatus('Active');
  await expect(clientsPage.rows).toHaveCount(1);
  await clientsPage.filterByStatus('Inactive');
  await expect(page.locator('main')).toContainText('No clients found');
});
