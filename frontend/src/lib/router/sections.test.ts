import { describe, expect, it } from 'vitest';
import { PAGE_PERMISSIONS } from './permissions';
import { sectionTabs } from './sections';

describe('sectionTabs', () => {
  it('keeps the record of the page', () => {
    expect(sectionTabs('/clients/42/credit').map((tab) => tab.href)).toEqual(['/clients/42', '/clients/42/addresses', '/clients/42/credit']);
  });

  it('does not take a fixed page or a form for a record', () => {
    expect(sectionTabs('/clients/import')[0].href).toBe('/clients');
    expect(sectionTabs('/clients/new')).toEqual([]);
    expect(sectionTabs('/orders')).toEqual([]);
  });

  it('leads only to pages that exist', () => {
    for (const path of ['/clients', '/clients/[id]', '/payments', '/bank', '/bills', '/products', '/products/[id]', '/inventory', '/warehouse/[id]', '/time', '/documents', '/users']) {
      const tabs = sectionTabs(path);
      expect(tabs.length).toBeGreaterThan(1);
      for (const tab of tabs) expect(PAGE_PERMISSIONS).toHaveProperty([tab.href]);
    }
  });
});
