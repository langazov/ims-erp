import { t } from '$lib/i18n';

export interface SectionTab {
  href: string;
  label: string;
}

/** The pages that belong together. A path with [id] is a page of one record. */
const SECTIONS: SectionTab[][] = [
  [
    { href: '/clients', label: t('Clients') },
    { href: '/clients/import', label: t('Import') },
    { href: '/clients/bulk', label: t('Bulk Edit') },
    { href: '/clients/merge', label: t('Merge Duplicates') }
  ],
  [
    { href: '/clients/[id]', label: t('Overview') },
    { href: '/clients/[id]/addresses', label: t('Addresses') },
    { href: '/clients/[id]/credit', label: t('Credit') }
  ],
  [
    { href: '/payments', label: t('Payments') },
    { href: '/payments/reconcile', label: t('Reconcile') },
    { href: '/payments/payouts', label: t('Payouts') },
    { href: '/payments/disputes', label: t('Disputes') }
  ],
  [
    { href: '/bank', label: t('Accounts') },
    { href: '/bank/transactions', label: t('Transactions') }
  ],
  [
    { href: '/bills', label: t('Bills') },
    { href: '/bills/vat-ledger', label: t('Purchase Ledger') }
  ],
  [
    { href: '/products', label: t('Products') },
    { href: '/products/categories', label: t('Categories') }
  ],
  [
    { href: '/products/[id]', label: t('Overview') },
    { href: '/products/[id]/pricing', label: t('Pricing') },
    { href: '/products/[id]/variants', label: t('Variants') }
  ],
  [
    { href: '/inventory', label: t('Stock Levels') },
    { href: '/inventory/items', label: t('Items') },
    { href: '/inventory/adjustments', label: t('Adjustments') },
    { href: '/inventory/reservations', label: t('Reservations') },
    { href: '/inventory/transactions', label: t('Transactions') },
    { href: '/inventory/cycle-counts', label: t('Cycle Counts') }
  ],
  [
    { href: '/warehouse/[id]', label: t('Overview') },
    { href: '/warehouse/[id]/locations', label: t('Locations') },
    { href: '/warehouse/[id]/operations', label: t('Operations') }
  ],
  [
    { href: '/time', label: t('My Time') },
    { href: '/time/approvals', label: t('Approval') },
    { href: '/time/projects', label: t('Projects') },
    { href: '/time/positions', label: t('Positions') },
    { href: '/time/billing', label: t('Invoicing') },
    { href: '/time/reports', label: t('Statistics') }
  ],
  [
    { href: '/documents', label: t('Documents') },
    { href: '/documents/search', label: t('Search') }
  ],
  [
    { href: '/users', label: t('Users') },
    { href: '/users/roles', label: t('Roles') },
    { href: '/users/permissions', label: t('Permissions') },
    { href: '/users/authy', label: t('Move to IMS Authy') }
  ]
];

/** The tabs to show on a page, with the id of the record in place. Forms and other pages have none. */
export function sectionTabs(path: string): SectionTab[] {
  // Fixed pages come first, so that /clients/import is not taken for a client
  const fixed = SECTIONS.find((tabs) => tabs.some((tab) => tab.href === path));
  if (fixed) return fixed;
  for (const tabs of SECTIONS) {
    for (const tab of tabs) {
      const id = tab.href.includes('[id]') && path.match(new RegExp(`^${tab.href.replace('[id]', '([^/]+)')}$`))?.[1];
      if (id && id !== 'new') return tabs.map((other) => ({ ...other, href: other.href.replace('[id]', id) }));
    }
  }
  return [];
}
