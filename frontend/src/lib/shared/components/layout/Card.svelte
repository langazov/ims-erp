<script lang="ts">
  import { cn } from '$lib/shared/utils/helpers';

  export let padding: 'none' | 'sm' | 'md' | 'lg' = 'md';
  export let hover = false;
  export let bordered = true;
  export let title = '';
</script>

<div
  class={cn(
    'min-w-0 bg-white dark:bg-gray-800 rounded-lg',
    bordered && 'border border-gray-200 dark:border-gray-700',
    hover && 'hover:shadow-md transition-shadow duration-200',
    padding === 'none' && '',
    padding === 'sm' && 'p-4',
    padding === 'md' && 'p-4 sm:p-5',
    padding === 'lg' && 'p-5 sm:p-7',
    $$props.class
  )}
>
  {#if title}<h2 class="section-title">{title}</h2>{/if}
  <slot />
</div>
