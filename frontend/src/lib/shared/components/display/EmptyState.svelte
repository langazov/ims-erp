<script lang="ts">
  import { t } from '$lib/i18n';
  export let title: string = t('No data found');
  export let description: string = '';
  export let actionLabel: string = '';
  export let actionHref: string = '';
  export let icon: string = 'file';

  import Icon from './Icon.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import { createEventDispatcher } from 'svelte';
  const dispatch = createEventDispatcher();
</script>

<div class="flex flex-col items-center justify-center px-4 py-12 text-center">
  <Icon name={icon} size={36} class="mb-4 text-gray-400" />
  <h3 class="text-lg font-semibold text-gray-900 dark:text-white mb-2">{title}</h3>
  {#if description}
    <p class="text-sm text-gray-500 dark:text-gray-400 max-w-sm mb-5">{description}</p>
  {/if}
  {#if actionLabel}
    {#if actionHref}
      <Button variant="primary" href={actionHref}>{actionLabel}</Button>
    {:else}
      <Button variant="primary" on:click={() => dispatch('action')}>{actionLabel}</Button>
    {/if}
  {/if}
  <slot />
</div>
