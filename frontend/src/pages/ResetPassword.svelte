<script lang="ts">
  import { t } from '$lib/i18n';
  import { page } from '$lib/router';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { resetPassword } from '$lib/shared/api/auth';

  // The link from the mail or the invitation holds a token that works once.
  const token = $page.url.searchParams.get('token') ?? '';

  let password = $state('');
  let repeated = $state('');
  let error = $state('');
  let loading = $state(false);
  let done = $state(false);

  async function handleSubmit(event: Event) {
    event.preventDefault();
    error = password === repeated ? '' : t('The passwords do not match');
    if (error) return;
    loading = true;
    try {
      await resetPassword(token, password);
      done = true;
    } catch (err) {
      error = errorMessage(err, t('Failed to set the password'));
    } finally {
      loading = false;
    }
  }
</script>

<svelte:head>
  <title>{t('Choose a Password - ERP System')}</title>
  <meta name="referrer" content="no-referrer" />
</svelte:head>

<div class="min-h-screen flex items-center justify-center bg-gray-50 dark:bg-gray-900 px-4 py-12">
  <div class="w-full max-w-md">
    <h1 class="mb-8 text-center text-2xl font-bold text-gray-900 dark:text-white">{t('Choose a password')}</h1>

    <div class="bg-white dark:bg-gray-800 rounded-2xl shadow-xl border border-gray-200 dark:border-gray-700 p-8 space-y-5">
      {#if done}
        <Alert variant="success">{t('Your password is set. You can sign in now.')}</Alert>
      {:else if !token}
        <Alert variant="error">{t('This link is not complete. Open it again from your mail or ask for a new one.')}</Alert>
      {:else}
        {#if error}
          <Alert variant="error">{error}</Alert>
        {/if}
        <form onsubmit={handleSubmit} class="space-y-5">
          <Input
            id="password"
            label={t('New password')}
            type="password"
            bind:value={password}
            required
            autocomplete="new-password"
            helpText={t('At least 8 characters, with upper and lower case letters and a number')}
          />
          <Input id="repeated" label={t('Repeat password')} type="password" bind:value={repeated} required autocomplete="new-password" />
          <Button type="submit" fullWidth {loading} disabled={loading}>{t('Set Password')}</Button>
        </form>
      {/if}
      <p class="text-center">
        <a href="/login" class="text-sm font-medium text-primary-600 hover:text-primary-500">{t('← Back to Login')}</a>
      </p>
    </div>
  </div>
</div>
