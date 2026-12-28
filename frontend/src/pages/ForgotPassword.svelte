<script lang="ts">
  import PublicPage from '$lib/shared/components/layout/PublicPage.svelte';
  import { t } from '$lib/i18n';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { requestPasswordReset } from '$lib/shared/api/auth';
  import { DEFAULT_TENANT_ID } from '$lib/shared/utils/tenant';

  let tenantId = $state('');
  let email = $state('');
  let loading = $state(false);
  let submitted = $state(false);
  let error = $state('');

  async function handleSubmit(event: Event) {
    event.preventDefault();
    error = '';
    loading = true;

    try {
      await requestPasswordReset(tenantId.trim() || DEFAULT_TENANT_ID, email.trim());
      submitted = true;
    } catch (err) {
      error = errorMessage(err, t('Failed to send reset link. Please try again.'));
    } finally {
      loading = false;
    }
  }
</script>

<svelte:head>
  <title>{t('Forgot Password - ERP System')}</title>
</svelte:head>

<PublicPage title={t('Forgot your password?')} description={t('Enter your email and we\'ll send you a reset link.')}>
      {#if submitted}
        <div class="text-center space-y-4">
          <div class="mx-auto h-12 w-12 rounded-full bg-emerald-100 flex items-center justify-center">
            <svg class="h-6 w-6 text-emerald-600" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7" />
            </svg>
          </div>
          <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{t('Check your email')}</h2>
          <p class="text-sm text-gray-600 dark:text-gray-400">
            {t('If that email is registered, you\'ll receive a password reset link shortly. Check your inbox and spam folder.')}
          </p>
          <a
            href="/login"
            class="inline-block mt-2 text-sm font-medium text-primary-600 hover:text-primary-500"
          >
            {t('← Back to Login')}
          </a>
        </div>
      {:else}
        {#if error}
          <div class="mb-6 p-4 rounded-lg bg-red-50 dark:bg-red-900/20 border border-red-200 dark:border-red-800">
            <div class="flex items-center gap-2">
              <svg class="h-5 w-5 text-red-500 dark:text-red-400 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                  d="M12 8v4m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
              </svg>
              <p class="text-sm text-red-700 dark:text-red-300">{error}</p>
            </div>
          </div>
        {/if}

        <form onsubmit={handleSubmit} class="space-y-5">
          <Input
            id="tenantId"
            label={t('Tenant ID')}
            type="text"
            bind:value={tenantId}
            helpText={t('Leave empty to use the default tenant')}
            autocomplete="organization"
          />
          <Input
            id="email"
            label={t('Email address')}
            type="email"
            bind:value={email}
            placeholder={t('you@example.com')}
            required
            autocomplete="email"
          />

          <Button type="submit" fullWidth {loading} disabled={loading}>
            {#if loading}
              {t('Sending...')}
            {:else}
              {t('Send Reset Link')}
            {/if}
          </Button>
        </form>

        <div class="mt-6 text-center">
          <a href="/login" class="text-sm font-medium text-primary-600 hover:text-primary-500">
            {t('← Back to Login')}
          </a>
        </div>
      {/if}
</PublicPage>
