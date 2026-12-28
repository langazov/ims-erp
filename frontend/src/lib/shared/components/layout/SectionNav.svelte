<script lang="ts">
  import { t } from '$lib/i18n';
  import { page } from '$lib/router';
  import { mayOpen } from '$lib/router/permissions';
  import { sectionTabs } from '$lib/router/sections';

  const path = $derived($page.url.pathname);
  const tabs = $derived(sectionTabs(path).filter((tab) => $mayOpen(tab.href)));
</script>

{#if tabs.length > 1}
  <nav class="section-nav" aria-label={t('Pages of this section')}>
    {#each tabs as tab (tab.href)}
      <a href={tab.href} aria-current={tab.href === path ? 'page' : undefined}>{tab.label}</a>
    {/each}
  </nav>
{/if}

<style>
  /* The tabs go on in a second line where there is no room, so none is out of sight */
  .section-nav {
    display: flex;
    flex-wrap: wrap;
    gap: 0 1.5rem;
    padding: 0 1.5rem;
    background: var(--surface);
    border-bottom: 1px solid var(--line);
  }
  a {
    padding: 0.625rem 0;
    border-bottom: 3px solid transparent;
    color: var(--muted);
    font-size: 0.9375rem;
    font-weight: 500;
    white-space: nowrap;
  }
  a:hover { color: var(--ink); border-color: var(--line-strong); }
  a[aria-current] { color: var(--ink); font-weight: 650; border-color: var(--accent); }

  @media (max-width: 767px) {
    .section-nav { gap: 0 1.125rem; padding: 0 1rem; }
    a { padding: 0.5rem 0; }
  }
</style>
