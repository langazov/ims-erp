<script lang="ts">
  import { t } from '$lib/i18n';
  import { fly } from 'svelte/transition';
  import { clickOutside } from '$lib/shared/utils/helpers';
  import { can } from '$lib/shared/stores/permissions';
  import Icon from '$lib/shared/components/display/Icon.svelte';
  import { Plus } from 'lucide-svelte';
  import { mayOpen } from '$lib/router/permissions';

  const actions = [
    { icon: 'clients', label: t('New Client'), href: '/clients/new' },
    { icon: 'orders', label: t('New Order'), href: '/orders/new' },
    { icon: 'invoices', label: t('New Invoice'), href: '/invoices/new' },
    { icon: 'payments', label: t('Record Payment'), href: '/payments/new' },
    { icon: 'bills', label: t('New Bill'), href: '/bills/new' },
    { icon: 'suppliers', label: t('New Supplier'), href: '/suppliers/new' },
    { icon: 'products', label: t('New Product'), href: '/products/new' },
    { icon: 'operation', label: t('Warehouse Operation'), href: '/warehouse', needs: 'warehouse:write' }
  ];

  let isOpen = false;
  let box: HTMLDivElement;

  $: allowed = actions.filter((action) => $mayOpen(action.href) && (!action.needs || $can(action.needs)));

  function handleKeydown(event: KeyboardEvent) {
    if (event.key !== 'Escape' || !isOpen) return;
    isOpen = false;
    box.querySelector('button')?.focus();
  }
</script>

{#if allowed.length}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="quick-create-menu" bind:this={box} use:clickOutside={() => (isOpen = false)} on:keydown={handleKeydown}>
    <button class="trigger" aria-label={t('Quick create')} aria-expanded={isOpen} on:click={() => (isOpen = !isOpen)}>
      <Plus size={18} strokeWidth={2.25} />
      <span>{t('New')}</span>
    </button>

    {#if isOpen}
      <ul class="menu" transition:fly={{ y: -6, duration: 120 }}>
        {#each allowed as action (action.label)}
          <li>
            <a href={action.href} on:click={() => (isOpen = false)}>
              <Icon name={action.icon} />
              {action.label}
            </a>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
{/if}

<style>
  .quick-create-menu { position: relative; }

  .trigger {
    display: flex;
    align-items: center;
    gap: 0.375rem;
    height: 2.25rem;
    padding: 0 0.875rem 0 0.625rem;
    border-radius: 0.375rem;
    background: var(--color-primary-600);
    color: #fff;
    font-size: 0.9375rem;
    font-weight: 600;
    white-space: nowrap;
  }
  .trigger:hover { background: var(--color-primary-700); }

  .menu {
    position: absolute;
    top: calc(100% + 0.5rem);
    right: 0;
    z-index: 50;
    width: max-content;
    min-width: 15rem;
    max-width: calc(100vw - 1.5rem);
    margin: 0;
    padding: 0.375rem;
    list-style: none;
    background: var(--surface);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    box-shadow: var(--shadow-xl);
  }
  .menu a { display: flex; align-items: center; gap: 0.75rem; padding: 0.5rem 0.75rem; border-radius: 0.25rem; color: var(--ink-soft); font-size: 0.9375rem; }
  .menu a:hover { background: var(--sunken); color: var(--ink); }

  @media (max-width: 767px) {
    .trigger { padding: 0 0.5rem; }
    .trigger span { display: none; }
    .menu { position: fixed; inset: calc(var(--topbar-height) + 0.25rem) 0.5rem auto auto; }
  }
</style>
