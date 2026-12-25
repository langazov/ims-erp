<script lang="ts">
  import CompanyForm from '../components/CompanyForm.svelte';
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
    passwordError = newPassword === repeated ? '' : 'The new passwords do not match';
    if (passwordError) return;
    saving = true;
    try {
      await changePassword(currentPassword, newPassword);
      currentPassword = newPassword = repeated = '';
      toast.success('Password changed');
    } catch (error) {
      passwordError = errorMessage(error, 'Failed to change the password');
    } finally {
      saving = false;
    }
  }

  const themes: { value: Theme; label: string }[] = [
    { value: 'light', label: 'Light' },
    { value: 'dark', label: 'Dark' },
    { value: 'auto', label: 'Match system' }
  ];
</script>

<svelte:head>
  <title>Settings | ERP System</title>
</svelte:head>

<div class="mx-auto max-w-3xl space-y-6 p-6">
  <h1 class="text-3xl font-bold text-gray-900 dark:text-white">Settings</h1>

  <Card>
    <fieldset class="space-y-3">
      <legend class="mb-2 text-lg font-semibold text-gray-900 dark:text-white">Theme</legend>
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

  {#if $currentUser && grants($currentUser.permissions ?? [], 'invoice:read')}
    <Card>
      <CompanyForm readonly={!grants($currentUser.permissions ?? [], 'company:write')} />
    </Card>
  {/if}

  {#if $currentUser}
    <Card>
      <h2 class="mb-2 text-lg font-semibold text-gray-900 dark:text-white">Account</h2>
      <p class="text-sm text-gray-700 dark:text-gray-300">
        Signed in as {$currentUser.email}.
        <a class="font-medium text-primary-600 hover:text-primary-500" href="/users/{$currentUser.id}">View profile</a>
      </p>
    </Card>

    <Card>
      <h2 class="mb-4 text-lg font-semibold text-gray-900 dark:text-white">Change password</h2>
      <form class="space-y-4" onsubmit={savePassword}>
        {#if passwordError}
          <Alert variant="error">{passwordError}</Alert>
        {/if}
        <Input id="currentPassword" label="Current password" type="password" bind:value={currentPassword} required autocomplete="current-password" />
        <Input id="newPassword" label="New password" type="password" bind:value={newPassword} required autocomplete="new-password" />
        <Input id="repeatedPassword" label="Repeat new password" type="password" bind:value={repeated} required autocomplete="new-password" />
        <Button type="submit" loading={saving}>Change Password</Button>
      </form>
    </Card>
  {/if}
</div>
