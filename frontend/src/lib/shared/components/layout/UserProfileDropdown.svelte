<script lang="ts">
  import { label, t } from '$lib/i18n';
  import LanguageSwitch from '$lib/shared/components/forms/LanguageSwitch.svelte';
  import { createEventDispatcher } from 'svelte';
  import { fly, fade } from 'svelte/transition';
  import { clickOutside } from '$lib/shared/utils/helpers';
  import Avatar from '$lib/shared/components/display/Avatar.svelte';
  import { auth, currentUser } from '$lib/shared/stores/auth';
  import { goto } from '$lib/router';
  import { mayOpen } from '$lib/router/permissions';

  const dispatch = createEventDispatcher();

  let isOpen = false;
  $: user = $currentUser;
  $: fullName = user ? `${user.firstName} ${user.lastName}`.trim() || user.email : '';
  $: displayName = fullName || t('User');
  $: initials = fullName || 'U';
  $: role = user ? user.role || user.tenantRole || t('User') : '';

  function toggleDropdown() {
    isOpen = !isOpen;
  }

  function closeDropdown() {
    isOpen = false;
  }

  function handleProfile() {
    closeDropdown();
    if ($currentUser) goto(`/users/${$currentUser.id}`);
  }

  function handleSettings() {
    closeDropdown();
    goto('/settings');
  }

  function handleLogout() {
    closeDropdown();
    auth.logout();
  }
</script>

<div class="user-profile-dropdown" use:clickOutside={closeDropdown}>
  <button
    class="profile-trigger"
    on:click={toggleDropdown}
    aria-expanded={isOpen}
    aria-haspopup="true"
  >
    <Avatar
      fallback={initials}
      size="sm"
      shape="circle"
    />
      <div class="user-info">
        <span class="user-name">{displayName}</span>
        <span class="user-role">{label(role)}</span>
      </div>
      <svg
        class="dropdown-arrow"
        class:open={isOpen}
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
  </button>

  {#if isOpen}
    <div
      class="dropdown-menu"
        transition:fly={{ y: -10, duration: 200 }}
    >
      <div class="dropdown-header">
        <Avatar fallback={initials} size="lg" shape="circle" />
        <div class="header-info">
          <span class="header-name">{displayName}</span>
          <span class="header-email">{user?.email || ''}</span>
          <span class="header-role">{label(role)}</span>
        </div>
      </div>

      <div class="dropdown-divider"></div>

      <div class="dropdown-section">
        {#if $mayOpen(`/users/${user?.id}`)}
        <button class="dropdown-item" on:click={handleProfile}>
          <svg class="item-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              stroke-width="2"
              d="M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z"
            />
          </svg>
          <span class="item-label">{t('Profile')}</span>
        </button>
        {/if}
        <button class="dropdown-item" on:click={handleSettings}>
          <svg class="item-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              stroke-width="2"
              d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z"
            />
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              stroke-width="2"
              d="M15 12a3 3 0 11-6 0 3 3 0 016 0z"
            />
          </svg>
          <span class="item-label">{t('Settings')}</span>
        </button>
        <div class="px-4 py-2"><LanguageSwitch /></div>
      </div>

      <div class="dropdown-divider"></div>

      <div class="dropdown-section">
        <button class="dropdown-item logout" on:click={handleLogout}>
          <svg class="item-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              stroke-width="2"
              d="M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1"
            />
          </svg>
          <span class="item-label">{t('Sign Out')}</span>
        </button>
      </div>
    </div>
  {/if}
</div>

<style>
  .user-profile-dropdown { position: relative; }

  .profile-trigger { display: flex; align-items: center; gap: 0.625rem; padding: 0.25rem 0.375rem; border-radius: 0.375rem; }
  .profile-trigger:hover { background: var(--sunken); }

  .user-info { display: flex; flex-direction: column; max-width: 12rem; text-align: left; line-height: 1.2; }
  .user-name { color: var(--ink); font-size: 0.9375rem; font-weight: 600; overflow-wrap: anywhere; }
  .user-role { color: var(--muted); font-size: 0.8125rem; text-transform: capitalize; }
  .dropdown-arrow { width: 1rem; height: 1rem; flex-shrink: 0; color: var(--faint); }

  .dropdown-menu {
    position: absolute;
    top: calc(100% + 0.5rem);
    right: 0;
    z-index: 50;
    width: 18rem;
    max-width: calc(100vw - 1.5rem);
    max-height: calc(100dvh - 5rem);
    overflow-y: auto;
    background: var(--surface);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    box-shadow: var(--shadow-xl);
  }

  .dropdown-header { display: flex; align-items: center; gap: 0.75rem; padding: 1rem; }
  .header-info { display: flex; flex-direction: column; min-width: 0; line-height: 1.35; overflow-wrap: anywhere; }
  .header-name { color: var(--ink); font-weight: 650; }
  .header-email, .header-role { color: var(--muted); font-size: 0.875rem; }
  .header-role { text-transform: capitalize; }

  .dropdown-divider { height: 1px; background: var(--line); }
  .dropdown-section { padding: 0.5rem; }
  .dropdown-item {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    width: 100%;
    padding: 0.5rem 0.75rem;
    border-radius: 0.375rem;
    color: var(--ink-soft);
    font-size: 0.9375rem;
    text-align: left;
  }
  .dropdown-item:hover { background: var(--sunken); color: var(--ink); }
  .dropdown-item.logout { color: var(--color-error-600); }
  :global(.dark) .dropdown-item.logout { color: var(--color-error-400); }
  .item-icon { width: 1.25rem; height: 1.25rem; flex-shrink: 0; }

  @media (max-width: 1023px) {
    .user-info, .dropdown-arrow { display: none; }
  }
</style>
