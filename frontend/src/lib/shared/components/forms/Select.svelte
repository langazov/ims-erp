<script lang="ts">
  import { t } from '$lib/i18n';
  import { createEventDispatcher } from 'svelte';
  import { cn } from '$lib/shared/utils/helpers';

  export let id: string | undefined = undefined;
  export let label = '';
  export let value: any = '';
  export let options: { value: string | number | boolean | null; label: string; disabled?: boolean }[] = [];
  export let placeholder = t('Select an option');
  export let error = '';
  export let helpText = '';
  export let required = false;
  export let disabled = false;
  export let name: string | undefined = undefined;

  const dispatch = createEventDispatcher();

  let isOpen = false;

  function handleSelect(option: typeof options[0]) {
    if (!option.disabled) {
      value = option.value;
      isOpen = false;
      dispatch('change', value);
    }
  }

  let place = '';

  /** Places the list over everything else, so that no dialog or card can cut it off. */
  function handleToggle(event: MouseEvent) {
    if (disabled) return;
    isOpen = !isOpen;
    if (!isOpen) return;
    const button = (event.currentTarget as HTMLElement).getBoundingClientRect();
    const below = window.innerHeight - button.bottom - 12;
    const above = button.top - 12;
    const upwards = below < 200 && above > below;
    place = `left: ${button.left}px; min-width: ${button.width}px; max-width: calc(100vw - ${button.left}px - 8px); max-height: ${Math.min(320, upwards ? above : below)}px; ` +
      (upwards ? `bottom: ${window.innerHeight - button.top + 4}px` : `top: ${button.bottom + 4}px`);
  }

  /** The list does not move with the page */
  function closeOnScroll(event: Event) {
    if (isOpen && !(event.target instanceof Element && event.target.closest('[role=listbox]'))) isOpen = false;
  }

  let box: HTMLDivElement;

  function handleKeydown(event: KeyboardEvent) {
    if (!isOpen) return;
    if (event.key === 'Escape') {
      isOpen = false;
      box.querySelector('button')?.focus();
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      const buttons = [...box.querySelectorAll<HTMLButtonElement>('button:not(:disabled)')];
      const next = buttons.indexOf(document.activeElement as HTMLButtonElement) + (event.key === 'ArrowDown' ? 1 : -1);
      buttons[Math.min(Math.max(next, 0), buttons.length - 1)].focus();
    }
  }

  function handleFocusOut(event: FocusEvent) {
    if (!box.contains(event.relatedTarget as Node | null)) isOpen = false;
  }

  $: selectedOption = options.find((opt) => opt.value === value);
  $: displayValue = selectedOption?.label ?? placeholder;
  $: isPlaceholder = !selectedOption;
</script>

<svelte:window on:scroll|capture={closeOnScroll} on:resize={() => (isOpen = false)} />

<div class="space-y-1">
  {#if label}
    <label for={id} class="block text-sm font-medium text-gray-700 dark:text-gray-300">
      {label}
      {#if required}
        <span class="text-red-500">*</span>
      {/if}
    </label>
  {/if}

  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="relative" bind:this={box} on:keydown={handleKeydown} on:focusout={handleFocusOut}>
    <button
      type="button"
      {id}
      {name}
      {disabled}
      class={cn(
        'w-full min-h-10 rounded-md border py-2 pl-3 pr-8 text-left text-sm',
        'bg-white dark:bg-gray-800',
        'text-gray-900 dark:text-white',
        'border-gray-300 dark:border-gray-600',
        'focus:outline-none focus:ring-2 focus:ring-primary-500 focus:border-transparent',
        'disabled:bg-gray-100 dark:disabled:bg-gray-700 disabled:cursor-not-allowed',
        'transition-colors duration-150',
        error ? 'border-red-500' : 'hover:border-gray-400',
        isOpen && 'ring-2 ring-primary-500 border-transparent'
      )}
      class:text-gray-500={isPlaceholder}
      on:click={handleToggle}
      aria-expanded={isOpen}
      aria-haspopup="listbox"
    >
      <span class="block truncate" title={displayValue}>{displayValue}</span>
      <span
        class="absolute inset-y-0 right-0 flex items-center pr-2 pointer-events-none"
      >
        <svg
          class="w-5 h-5 text-gray-400"
          fill="none"
          stroke="currentColor"
          viewBox="0 0 24 24"
        >
          <path
            stroke-linecap="round"
            stroke-linejoin="round"
            stroke-width="2"
            d="M19 9l-7 7-7-7"
          />
        </svg>
      </span>
    </button>

    {#if isOpen}
      <div
        style={place}
        class="fixed z-[60] bg-white dark:bg-gray-800 rounded-md border border-gray-300 dark:border-gray-600 shadow-lg overflow-y-auto"
        role="listbox"
        tabindex="-1"
        on:mousedown|preventDefault
      >
        {#if placeholder && !required}
          <button
            type="button"
            class="w-full px-4 py-2 text-left text-sm text-gray-500 hover:bg-gray-100 dark:hover:bg-gray-700"
            role="option"
            aria-selected={isPlaceholder}
            on:click={() => handleSelect({ value: '', label: placeholder })}
          >
            {placeholder}
          </button>
        {/if}
        {#each options as option}
          <button
            type="button"
            class="w-full px-4 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-gray-700"
            class:bg-primary-50={option.value === value}
            class:text-primary-700={option.value === value}
            class:dark:bg-primary-900={option.value === value}
            class:dark:text-primary-300={option.value === value}
            class:opacity-50={option.disabled}
            class:cursor-not-allowed={option.disabled}
            disabled={option.disabled}
            role="option"
            aria-selected={option.value === value}
            on:click={() => handleSelect(option)}
          >
            {option.label}
          </button>
        {/each}
      </div>
    {/if}
  </div>

  {#if error}
    <p class="text-sm text-red-600 dark:text-red-400">{error}</p>
  {:else if helpText}
    <p class="text-sm text-gray-500 dark:text-gray-400">{helpText}</p>
  {/if}
</div>
