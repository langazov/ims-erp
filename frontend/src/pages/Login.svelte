<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from '$lib/i18n';
  import LanguageSwitch from '$lib/shared/components/forms/LanguageSwitch.svelte';
  import { goto } from '$lib/router';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import { authyLoginUrl, getSignInOptions } from '$lib/shared/api/auth';
  import { auth } from '$lib/shared/stores/auth';
  import { DEFAULT_TENANT_ID } from '$lib/shared/utils/tenant';

  let tenantId = $state('');
  let email = $state('');
  let password = $state('');
  let error = $state('');
  let loading = $state(false);
  let options = $state<{ local: boolean; authy: boolean } | null>(null);

  // The emergency administrator still has a password when everyone else uses IMS Authy
  const emergency = new URLSearchParams(window.location.search).has('emergency');
  const VERIFIER = 'authy_verifier';

  const problems: Record<string, string> = {
    cancelled: t('Signing in with IMS Authy was cancelled.'),
    expired: t('This sign-in has expired. Start again.'),
    unavailable: t('IMS Authy cannot be reached. Try again in a moment.'),
    off: t('Signing in with IMS Authy is not set up.')
  };

  onMount(async () => {
    const answer = new URLSearchParams(window.location.hash.slice(1));
    if (answer.size) history.replaceState(history.state, '', window.location.pathname + window.location.search);
    const code = answer.get('code');
    if (code) await finishAuthy(code);
    else if (answer.has('error')) error = problems[answer.get('error') ?? ''] ?? t('Login failed. Please try again.');
    // Without an answer, the password form is better than nothing
    options = await getSignInOptions().catch(() => ({ local: true, authy: false }));
  });

  const base64url = (bytes: Uint8Array) => btoa(String.fromCharCode(...bytes)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');

  /** Only the browser that has the verifier can use the code that comes back. */
  async function startAuthy() {
    loading = true;
    error = '';
    const verifier = base64url(crypto.getRandomValues(new Uint8Array(32)));
    sessionStorage.setItem(VERIFIER, verifier);
    const sum = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(verifier));
    window.location.assign(authyLoginUrl(base64url(new Uint8Array(sum))));
  }

  async function finishAuthy(code: string) {
    const verifier = sessionStorage.getItem(VERIFIER) ?? '';
    sessionStorage.removeItem(VERIFIER);
    loading = true;
    const result = await auth.loginWithAuthy(code, verifier);
    loading = false;
    if (result.success) goto('/');
    else error = result.error;
  }


  async function handleSubmit(event: Event) {
    event.preventDefault();
    error = '';
    loading = true;

    const tenantToUse = tenantId.trim() || DEFAULT_TENANT_ID;

    try {
      const result = await auth.login(tenantToUse, email, password);
      if (result.success) {
        goto('/');
      } else {
        error = result.error || t('Login failed. Please try again.');
      }
    } catch {
      error = t('An unexpected error occurred. Please try again.');
    } finally {
      loading = false;
    }
  }

  function handleKeydown(event: KeyboardEvent) {
    if (event.key === 'Enter' && !event.shiftKey) {
      handleSubmit(event);
    }
  }
</script>

<svelte:head>
  <title>{t('Login - ERP System')}</title>
</svelte:head>

<div class="min-h-screen flex items-center justify-center bg-gray-50 dark:bg-gray-900 px-4 py-12">
  <div class="w-full max-w-md">
    <div class="text-center mb-8">
      <div
        class="mx-auto h-12 w-12 rounded-xl bg-primary-600 flex items-center justify-center mb-4"
      >
        <svg
          class="h-7 w-7 text-white"
          fill="none"
          viewBox="0 0 24 24"
          stroke="currentColor"
        >
          <path
            stroke-linecap="round"
            stroke-linejoin="round"
            stroke-width="2"
            d="M19 21V5a2 2 0 00-2-2H7a2 2 0 00-2 2v16m14 0h2m-2 0h-5m-9 0H3m2 0h5M9 7h1m-1 4h1m4-4h1m-1 4h1m-5 10v-5a1 1 0 011-1h2a1 1 0 011 1v5m-4 0h4"
          />
        </svg>
      </div>
      <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Welcome back')}</h1>
      <p class="mt-2 text-gray-600 dark:text-gray-400">
        {t('Sign in to your ERP account')}
      </p>
    </div>

    <div class="bg-white dark:bg-gray-800 rounded-2xl shadow-xl border border-gray-200 dark:border-gray-700 p-8">
      {#if error}
        <div
          class="mb-6 p-4 rounded-lg bg-red-50 dark:bg-red-900/20 border border-red-200 dark:border-red-800"
        >
          <div class="flex items-center">
            <svg
              class="h-5 w-5 text-red-500 dark:text-red-400 mr-2"
              fill="none"
              viewBox="0 0 24 24"
              stroke="currentColor"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                stroke-width="2"
                d="M12 8v4m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
              />
            </svg>
            <p class="text-sm text-red-700 dark:text-red-300">{error}</p>
          </div>
        </div>
      {/if}

      {#if !options}
        <p class="text-center text-sm text-gray-600 dark:text-gray-400">{loading ? t('Signing in...') : t('Loading...')}</p>
      {/if}

      {#if options?.authy}
        <Button fullWidth {loading} disabled={loading} on:click={startAuthy}>{t('Sign in with IMS Authy')}</Button>
      {/if}

      {#if options?.authy && (options.local || emergency)}
        <p class="my-6 text-center text-sm text-gray-500 dark:text-gray-400">
          {options.local ? t('or with your ERP password') : t('For the emergency administrator only. Each sign-in is recorded.')}
        </p>
      {/if}

      {#if options && (options.local || emergency)}
      <form onsubmit={handleSubmit} class="space-y-5">
        <Input
          id="tenantId"
          label={t('Tenant ID')}
          type="text"
          bind:value={tenantId}
          placeholder={t('Enter your tenant ID')}
          helpText={t('Leave empty to use the default tenant')}
          autocomplete="organization"
        />

        <Input
          id="email"
          label={t('Email')}
          type="email"
          bind:value={email}
          placeholder={t('you@example.com')}
          required
          autocomplete="email"
          onkeydown={handleKeydown}
        />

        <Input
          id="password"
          label={t('Password')}
          type="password"
          bind:value={password}
          placeholder={t('Enter your password')}
          required
          autocomplete="current-password"
          onkeydown={handleKeydown}
        />

        <div class="text-right">
          <a
            href="/forgot-password"
            class="text-sm font-medium text-primary-600 hover:text-primary-500"
          >
            {t('Forgot password?')}
          </a>
        </div>

        <Button type="submit" fullWidth {loading} disabled={loading}>
          {#if loading}
            {t('Signing in...')}
          {:else}
            {t('Sign in')}
          {/if}
        </Button>
      </form>
      {/if}

      <div class="mt-6 text-center">
        <p class="text-sm text-gray-600 dark:text-gray-400">
          {t('Don\'t have an account? Contact your administrator.')}
        </p>
      </div>
    </div>

    <div class="mt-8 space-y-4 text-center">
      <LanguageSwitch />
      <p class="text-xs text-gray-500 dark:text-gray-400">
        {t('ERP System v1.0.0')}
      </p>
    </div>
  </div>
</div>
