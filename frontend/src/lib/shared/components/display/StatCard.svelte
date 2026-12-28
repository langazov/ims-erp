<script lang="ts">
  import { decimal, t } from '$lib/i18n';
  import Icon from './Icon.svelte';
  import { mayOpen } from '$lib/router/permissions';
  export let title: string;
  export let value: string | number;
  export let change: number | null = null; // percentage change, positive = good
  export let changeLabel: string = t('vs last period');
  export let icon: string = '';
  export let loading: boolean = false;
  export let href: string | undefined = undefined;

  /** The figure stays, but leads nowhere, for someone who may not open the page */
  $: target = href && $mayOpen(href) ? href : undefined;
  $: isPositive = change !== null && change >= 0;
</script>

<svelte:element
  this={target ? 'a' : 'div'}
  href={target}
  class="block rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800 {target ? 'transition-colors hover:border-primary-500' : ''}"
>
  <span class="flex items-center gap-2 text-sm font-medium text-gray-500 dark:text-gray-400">
    {#if icon}<Icon name={icon} size={18} />{/if}
    {title}
  </span>
  {#if loading}
    <span class="mt-3 block h-7 w-1/2 animate-pulse rounded bg-gray-200 dark:bg-gray-700"></span>
  {:else}
    <span class="mt-1.5 flex flex-wrap items-baseline gap-x-3">
      <span class="min-w-0 break-words text-xl font-bold proportional-nums sm:text-2xl text-gray-900 dark:text-white">{value}</span>
      {#if change !== null}
        <span class="text-sm font-semibold {isPositive ? 'text-green-700 dark:text-green-400' : 'text-red-600 dark:text-red-400'}">
          {isPositive ? '↑' : '↓'} {decimal(Math.abs(change), 1)}%
        </span>
      {/if}
    </span>
    {#if change !== null}
      <span class="block text-xs text-gray-500 dark:text-gray-400">{changeLabel}</span>
    {/if}
    <slot />
  {/if}
</svelte:element>
