<script lang="ts">
  import { language, languages, setLanguage, t } from '$lib/i18n';
</script>

<div class="inline-flex rounded-lg border border-gray-300 p-0.5 dark:border-gray-600" role="group" aria-label={t('Language')}>
  {#each languages as option (option.value)}
    <button
      type="button"
      lang={option.value}
      aria-pressed={option.value === language}
      class="rounded-md px-3 py-1 text-sm font-medium transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 {option.value ===
      language
        ? 'bg-primary-600 text-white'
        : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'}"
      onclick={() => setLanguage(option.value)}
    >
      {option.label}
    </button>
  {/each}
</div>
