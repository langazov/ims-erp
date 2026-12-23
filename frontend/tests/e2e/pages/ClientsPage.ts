import type { Locator, Page } from '@playwright/test';

export class ClientsPage {
  readonly rows: Locator;

  constructor(private page: Page) {
    this.rows = page.locator('tbody tr');
  }

  async goto(): Promise<void> {
    await this.page.goto('/clients');
  }

  /** Adds a client and stays on its page. */
  async create(data: { name: string; email: string; phone?: string; creditLimit?: string }): Promise<void> {
    await this.page.goto('/clients/new');
    await this.page.locator('#name').fill(data.name);
    await this.page.locator('#email').fill(data.email);
    await this.page.locator('#phone').fill(data.phone ?? '+359888123456');
    await this.page.locator('#creditLimit').fill(data.creditLimit ?? '500');
    await this.page.locator('#billingStreet').fill('1 Main St');
    await this.page.locator('#billingCity').fill('Sofia');
    await this.page.locator('#billingState').fill('Sofia');
    await this.page.locator('#billingPostalCode').fill('1000');
    await this.page.locator('#billingCountry').fill('Bulgaria');
    await this.submit();
  }

  async submit(): Promise<void> {
    await this.page.locator('main button[type="submit"]').click();
  }

  async search(query: string): Promise<void> {
    await this.page.locator('#search').fill(query);
    await this.page.locator('main').getByRole('button', { name: 'Search', exact: true }).click();
  }

  async filterByStatus(status: string): Promise<void> {
    await this.page.locator('#status').click();
    await this.page.getByRole('option', { name: status, exact: true }).click();
  }
}
