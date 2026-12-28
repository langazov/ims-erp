<script lang="ts">
  import { fitTable } from '$lib/shared/actions/fitTable';
  import { t } from '$lib/i18n';
  import type { TimeGroup } from '$lib/shared/api/time';
  import { amounts, canManage, duration, share } from '../display';

  let { title, groups }: { title: string; groups: TimeGroup[] } = $props();
</script>

<table use:fitTable class="w-full text-sm text-gray-700 dark:text-gray-300">
  <thead class="text-left text-xs text-gray-500">
    <tr>
      <th class="py-2 pr-3">{title}</th><th class="py-2 pr-3 text-right">{t('Hours')}</th><th class="py-2 pr-3 text-right">{t('Billable')}</th>
      {#if $canManage}<th class="py-2 pr-3 text-right">{t('Value')}</th><th class="py-2 text-right">{t('Invoiced')}</th>{/if}
    </tr>
  </thead>
  <tbody>
    {#each groups as group (group.id)}
      <tr class="border-t border-gray-100 dark:border-gray-700">
        <td class="py-2 pr-3">{group.name}</td>
        <td class="py-2 pr-3 text-right">{duration(group.minutes)}</td>
        <td class="py-2 pr-3 text-right">{share(group.billableMinutes, group.minutes)}%</td>
        {#if $canManage}<td class="py-2 pr-3 text-right">{amounts(group.value)}</td><td class="py-2 text-right">{amounts(group.invoiced)}</td>{/if}
      </tr>
    {/each}
  </tbody>
</table>
