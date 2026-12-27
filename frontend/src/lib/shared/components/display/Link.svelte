<script lang="ts">
  import type { Snippet } from 'svelte';
  import { mayOpen } from '$lib/router/permissions';

  /** A link to another page. It is plain text for someone who may not open that page. */
  let { href, class: classes = '', children }: { href: string; class?: string; children: Snippet } = $props();
</script>

{#if $mayOpen(href)}<a {href} class={classes}>{@render children()}</a>{:else}<span>{@render children()}</span>{/if}
