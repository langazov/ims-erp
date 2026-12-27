<script lang="ts">
  import { t } from '$lib/i18n';
  import type { Option } from '$lib/shared/utils/options';
  import { roleOptions as loadRoleOptions } from '$lib/plugins/users/permissions';
  import { toast } from '$lib/shared/stores/toast';
  import { copyToClipboard } from '$lib/shared/utils/helpers';
  import { errorMessage } from '$lib/shared/api';
  import Checkbox from '$lib/shared/components/forms/Checkbox.svelte';
  import { onMount } from 'svelte';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import { createUser } from '$lib/shared/api/users';
  import type { UserRole } from '$lib/shared/api/users';

  let name = '';
  let email = '';
  let role: UserRole = 'user';
  let password = '';
  let confirmPassword = '';

  let errors: Record<string, string> = {};
  let submitting = false;
  let submitError: string | null = null;

  let roleOptions: Option[] = [];
  /** The new user chooses a password through a link */
  let invite = true;
  let inviteUrl = '';
  let newUserId = '';

  onMount(async () => {
    try {
      roleOptions = await loadRoleOptions();
    } catch (err) {
      submitError = errorMessage(err, t('Failed to load roles'));
    }
  });

  function validateForm(): boolean {
    errors = {};
    submitError = null;

    if (!name.trim()) {
      errors.name = t('Name is required');
    } else if (name.trim().length < 2) {
      errors.name = t('Name must be at least 2 characters');
    }

    if (!email.trim()) {
      errors.email = t('Email is required');
    } else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
      errors.email = t('Invalid email format');
    }

    if (invite) return Object.keys(errors).length === 0;

    if (!password) {
      errors.password = t('Password is required');
    } else if (password.length < 8) {
      errors.password = t('Password must be at least 8 characters');
    }

    if (password !== confirmPassword) {
      errors.confirmPassword = t('Passwords do not match');
    }

    return Object.keys(errors).length === 0;
  }

  async function handleSubmit() {
    if (!validateForm()) {
      return;
    }

    submitting = true;
    try {
      const user = await createUser({
        email: email.trim(),
        name: name.trim(),
        role,
        password: invite ? undefined : password
      });
      if (user.inviteUrl) {
        newUserId = user.id;
        inviteUrl = user.inviteUrl;
      } else {
        goto(`/users/${user.id}`);
      }
    } catch (error) {
      submitError = errorMessage(error, t('Failed to create user. Please try again.'));
    } finally {
      submitting = false;
    }
  }

  async function copyInvite() {
    try {
      await copyToClipboard(inviteUrl);
      toast.success(t('Link copied'));
    } catch {
      toast.error(t('Copying failed. Select the link and copy it yourself.'));
    }
  }

  function handleCancel() {
    goto('/users');
  }
</script>

<svelte:head>
  <title>{t('New User')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('New User')}</h1>
      <p class="page-description">{t('Add a new user to your system')}</p>
    </div>
  </div>

  {#if submitError}
    <Alert variant="error" dismissible on:dismiss={() => submitError = null} class="mb-4">
      {submitError}
    </Alert>
  {/if}

  {#if inviteUrl}
    <Card>
      <h2 class="section-title">{t('User created')}</h2>
      <p class="page-description">{t('Send this link to {0}. It lets them choose a password and works once.', email)}</p>
      <div class="my-4"><Input id="inviteUrl" label={t('Invitation link')} value={inviteUrl} readonly /></div>
      <div class="form-actions">
        <Button variant="secondary" on:click={copyInvite}>{t('Copy Link')}</Button>
        <Button variant="primary" on:click={() => goto(`/users/${newUserId}`)}>{t('Done')}</Button>
      </div>
    </Card>
  {:else}
  <Card>
    <form on:submit|preventDefault={handleSubmit}>
      <div class="form-section">
        <h2 class="section-title">{t('Basic Information')}</h2>
        <div class="form-grid">
          <div class="form-item full-width">
            <Input
              id="name"
              label={t('Full Name')}
              type="text"
              placeholder={t('Enter user\'s full name')}
              bind:value={name}
              required
              error={errors.name}
              disabled={submitting}
            />
          </div>
          <div class="form-item full-width">
            <Input
              id="email"
              label={t('Email Address')}
              type="email"
              placeholder={t('Enter email address')}
              bind:value={email}
              required
              error={errors.email}
              disabled={submitting}
            />
          </div>
          <div class="form-item full-width">
            <Select
              id="role"
              label={t('Role')}
              options={roleOptions}
              bind:value={role}
              required
              disabled={submitting}
            />
          </div>
        </div>
      </div>

      <div class="form-section">
        <h2 class="section-title">{t('Security')}</h2>
        <div class="form-grid">
          <div class="form-item full-width">
            <Checkbox id="invite" label={t('Let the user choose a password through a link')} bind:checked={invite} disabled={submitting} />
          </div>
          {#if !invite}
          <div class="form-item full-width">
            <Input
              id="password"
              label={t('Password')}
              type="password"
              placeholder={t('Enter password')}
              bind:value={password}
              required
              error={errors.password}
              disabled={submitting}
              helpText={t('Must be at least 8 characters')}
            />
          </div>
          <div class="form-item full-width">
            <Input
              id="confirmPassword"
              label={t('Confirm Password')}
              type="password"
              placeholder={t('Confirm password')}
              bind:value={confirmPassword}
              required
              error={errors.confirmPassword}
              disabled={submitting}
            />
          </div>
          {/if}
        </div>
      </div>

      <div class="form-actions">
        <Button variant="secondary" on:click={handleCancel} disabled={submitting}>
          {t('Cancel')}
        </Button>
        <Button variant="primary" type="submit" loading={submitting}>
          {submitting ? t('Creating...') : t('Create User')}
        </Button>
      </div>
    </form>
  </Card>
  {/if}
</div>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 900px;
    margin: 0 auto;
  }

  .page-header {
    margin-bottom: 1.5rem;
  }

  .page-title {
    font-size: 1.875rem;
    font-weight: 700;
    color: var(--color-gray-900);
    margin: 0;
  }

  .page-description {
    color: var(--color-gray-500);
    margin-top: 0.25rem;
  }

  .form-section {
    margin-bottom: 2rem;
  }

  .section-title {
    font-size: 1.125rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin-bottom: 1rem;
    padding-bottom: 0.5rem;
    border-bottom: 1px solid var(--color-gray-200);
  }

  .form-grid {
    display: grid;
    grid-template-columns: 1fr;
    gap: 1rem;
  }

  .form-item {
    min-width: 0;
  }

  .form-item.full-width {
    grid-column: 1 / -1;
  }

  .form-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.75rem;
    padding-top: 1.5rem;
    border-top: 1px solid var(--color-gray-200);
    margin-top: 2rem;
  }

  @media (max-width: 640px) {
    .form-actions {
      flex-direction: column-reverse;
    }
  }
</style>
