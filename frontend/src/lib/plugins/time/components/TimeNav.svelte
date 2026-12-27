<script lang="ts">
  import { t } from '$lib/i18n';
  import { page } from '$lib/router';
  import { canManage } from '../display';

  const links = $derived([
    { href: '/time', label: t('My Time') },
    ...($canManage
      ? [
          { href: '/time/approvals', label: t('Approval') },
          { href: '/time/projects', label: t('Projects') },
          { href: '/time/positions', label: t('Positions') },
          { href: '/time/billing', label: t('Invoicing') }
        ]
      : []),
    { href: '/time/reports', label: t('Statistics') }
  ]);
  const current = $derived(links.findLast((link) => $page.url.pathname.startsWith(link.href))?.href);
</script>

<nav class="flex flex-wrap gap-x-1 border-b border-gray-200 dark:border-gray-700" aria-label={t('Time Tracking')}>
  {#each links as link (link.href)}
    <a
      href={link.href}
      aria-current={link.href === current ? 'page' : undefined}
      class="-mb-px border-b-2 px-4 py-2 text-sm font-medium {link.href === current
        ? 'border-primary-600 text-primary-600 dark:border-primary-500 dark:text-primary-400'
        : 'border-transparent text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-300'}">{link.label}</a>
  {/each}
</nav>
