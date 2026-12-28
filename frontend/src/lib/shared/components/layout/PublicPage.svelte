<script lang="ts">
  import type { Snippet } from 'svelte';
  import { t } from '$lib/i18n';
  import LanguageSwitch from '$lib/shared/components/forms/LanguageSwitch.svelte';

  let { title, description = '', children }: { title: string; description?: string; children: Snippet } = $props();
</script>

<!-- The pages before signing in, next to the yellow paving stones of Sofia -->
<div class="public-page">
  <div class="paving" aria-hidden="true"></div>
  <main>
    <p class="brand">IMS ERP</p>
    <h1 class="page-title">{title}</h1>
    {#if description}<p class="page-description">{description}</p>{/if}
    <div class="content">{@render children()}</div>
    <footer>
      <LanguageSwitch />
      <span>{t('ERP System v1.0.0')}</span>
    </footer>
  </main>
</div>

<style>
  .public-page { display: grid; grid-template-columns: minmax(0, 5fr) minmax(0, 6fr); min-height: 100dvh; background: var(--surface); }

  .paving {
    background-color: #b98a1f;
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='192' height='168'%3E%3Cg fill='%23f4c13d'%3E%3Crect x='1' y='1' width='94' height='40' rx='2'/%3E%3Crect x='97' y='1' width='94' height='40' rx='2' fill='%23efb92f'/%3E%3Crect x='-47' y='43' width='94' height='40' rx='2' fill='%23f7cb57'/%3E%3Crect x='49' y='43' width='94' height='40' rx='2' fill='%23eab22a'/%3E%3Crect x='145' y='43' width='94' height='40' rx='2' fill='%23f7cb57'/%3E%3Crect x='1' y='85' width='94' height='40' rx='2' fill='%23f1bd38'/%3E%3Crect x='97' y='85' width='94' height='40' rx='2' fill='%23f7cb57'/%3E%3Crect x='-47' y='127' width='94' height='40' rx='2' fill='%23efb92f'/%3E%3Crect x='49' y='127' width='94' height='40' rx='2'/%3E%3Crect x='145' y='127' width='94' height='40' rx='2' fill='%23efb92f'/%3E%3C/g%3E%3C/svg%3E");
  }
  :global(.dark) .paving { filter: brightness(0.72); }

  main { display: flex; flex-direction: column; justify-content: center; width: 100%; max-width: 30rem; padding: 2rem 1.5rem; margin-inline: clamp(0rem, 6vw, 7rem) auto; }
  .brand { margin: 0 0 1.5rem; color: var(--link); font-size: 1.125rem; font-weight: 800; }
  .content { margin-top: 1.75rem; }
  footer { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0.75rem; margin-top: 2.5rem; color: var(--muted); font-size: 0.875rem; }

  @media (max-width: 1023px) {
    .public-page { grid-template-columns: 1fr; grid-template-rows: 5.25rem 1fr; }
    main { justify-content: flex-start; margin-inline: auto; }
  }
</style>
