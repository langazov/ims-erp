<script lang="ts">
  import { t } from '$lib/i18n';
  import LanguageSwitch from '$lib/shared/components/forms/LanguageSwitch.svelte';
  import CompanyForm from '../components/CompanyForm.svelte';
  import StripeCard from '../components/StripeCard.svelte';
  import { grants } from '$lib/plugins/users/permissions';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { changePassword } from '$lib/shared/api/auth';
  import { toast } from '$lib/shared/stores/toast';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import { currentUser } from '$lib/shared/stores/auth';
  import { theme, type Theme } from '$lib/shared/stores/theme';

  let currentPassword = $state('');
  let newPassword = $state('');
  let repeated = $state('');
  let passwordError = $state('');
  let saving = $state(false);

  async function savePassword(event: Event) {
    event.preventDefault();
    passwordError = newPassword === repeated ? '' : t('The new passwords do not match');
    if (passwordError) return;
    saving = true;
    try {
      await changePassword(currentPassword, newPassword);
      currentPassword = newPassword = repeated = '';
      toast.success(t('Password changed'));
    } catch (error) {
      passwordError = errorMessage(error, t('Failed to change the password'));
    } finally {
      saving = false;
    }
  }

  const themes: { value: Theme; label: string }[] = [
    { value: 'light', label: t('Light') },
    { value: 'dark', label: t('Dark') },
    { value: 'auto', label: t('Match system') }
  ];
</script>

<svelte:head>
  <title>{t('Settings')} | ERP System</title>
</svelte:head>

<div class="mx-auto max-w-3xl space-y-6 p-6">
  <h1 class="text-3xl font-bold text-gray-900 dark:text-white">{t('Settings')}</h1>

  <Card>
    <fieldset class="space-y-3">
      <legend class="mb-2 text-lg font-semibold text-gray-900 dark:text-white">{t('Theme')}</legend>
      {#each themes as option (option.value)}
        <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
          <input
            type="radio"
            name="theme"
            value={option.value}
            checked={$theme === option.value}
            onchange={() => theme.set(option.value)}
          />
          {option.label}
        </label>
      {/each}
    </fieldset>
  </Card>

  <Card>
    <h2 class="mb-3 text-lg font-semibold text-gray-900 dark:text-white">{t('Language')}</h2>
    <LanguageSwitch />
  </Card>

  {#if $currentUser && grants($currentUser.permissions ?? [], 'invoice:read')}
    <Card>
      <CompanyForm readonly={!grants($currentUser.permissions ?? [], 'company:write')} />
    </Card>
  {/if}

  {#if $currentUser && grants($currentUser.permissions ?? [], 'payment:read')}
    <Card>
      <StripeCard canManage={grants($currentUser.permissions ?? [], 'payment:delete')} />
    </Card>
  {/if}

  {#if $currentUser}
    <Card>
      <h2 class="mb-2 text-lg font-semibold text-gray-900 dark:text-white">{t('Account')}</h2>
      <p class="text-sm text-gray-700 dark:text-gray-300">
        {t('Signed in as {0}.', $currentUser.email)}
        <a class="font-medium text-primary-600 hover:text-primary-500" href="/users/{$currentUser.id}">{t('View profile')}</a>
      </p>
    </Card>

    <Card>
      <h2 class="mb-4 text-lg font-semibold text-gray-900 dark:text-white">{t('Change password')}</h2>
      <form class="space-y-4" onsubmit={savePassword}>
        {#if passwordError}
          <Alert variant="error">{passwordError}</Alert>
        {/if}
        <Input id="currentPassword" label={t('Current password')} type="password" bind:value={currentPassword} required autocomplete="current-password" />
        <Input id="newPassword" label={t('New password')} type="password" bind:value={newPassword} required autocomplete="new-password" />
        <Input id="repeatedPassword" label={t('Repeat new password')} type="password" bind:value={repeated} required autocomplete="new-password" />
        <Button type="submit" loading={saving}>{t('Change Password')}</Button>
      </form>
    </Card>
  {/if}
</div>
