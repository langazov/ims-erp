<script lang="ts">
  import { t } from '$lib/i18n';
  import { dateLocale } from '$lib/i18n/dates';
  import { onDestroy, onMount } from 'svelte';
  import { fly } from 'svelte/transition';
  import { clickOutside } from '$lib/shared/utils/helpers';
  import { formatDistanceToNow } from 'date-fns';
  import { errorMessage } from '$lib/shared/api';
  import { getNotifications, markNotificationsRead, type Notification } from '$lib/shared/api/activity';

  export let collapsed = false;

  const REFRESH_EVERY = 60_000;

  let isOpen = false;
  let notifications: Notification[] = [];
  let activeTab: 'all' | 'unread' = 'all';

  let error = '';
  let timer: ReturnType<typeof setInterval>;

  async function load() {
    try {
      notifications = await getNotifications();
      error = '';
    } catch (err) {
      error = errorMessage(err, t('Failed to load notifications'));
    }
  }

  onMount(() => {
    load();
    timer = setInterval(() => {
      if (!document.hidden) load();
    }, REFRESH_EVERY);
  });
  onDestroy(() => clearInterval(timer));

  $: unreadCount = notifications.filter((n) => !n.read).length;
  $: filteredNotifications = activeTab === 'unread' 
    ? notifications.filter((n) => !n.read) 
    : notifications;

  function toggleDropdown() {
    isOpen = !isOpen;
    if (isOpen) load();
  }

  function closeDropdown() {
    isOpen = false;
  }

  /** Shows the change at once and takes it back if the server refuses. */
  async function markRead(ids: string[]) {
    const before = notifications;
    notifications = notifications.map((n) => (ids.includes(n.id) ? { ...n, read: true } : n));
    try {
      await markNotificationsRead(ids);
    } catch (err) {
      notifications = before;
      error = errorMessage(err, t('Failed to mark as read'));
    }
  }

  function markAsRead(id: string) {
    if (notifications.some((n) => n.id === id && !n.read)) markRead([id]);
  }

  function markAllAsRead() {
    markRead(notifications.filter((n) => !n.read).map((n) => n.id));
  }

  function getIconForType(type: Notification['type']): string {
    const icons = {
      error: 'M12 8v4m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z',
      warning: 'M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z',
      info: 'M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z',
    };
    return icons[type];
  }

  function getColorForType(type: Notification['type']): string {
    const colors = {
      error: 'text-red-500 bg-red-50',
      warning: 'text-yellow-500 bg-yellow-50',
      info: 'text-blue-500 bg-blue-50',
    };
    return colors[type];
  }

  function formatTime(date: string): string {
    return formatDistanceToNow(new Date(date), { addSuffix: true, locale: dateLocale });
  }
</script>

<div class="notification-center" use:clickOutside={closeDropdown}>
  <button
    class="notification-trigger"
    class:collapsed
    on:click={toggleDropdown}
    aria-expanded={isOpen}
    aria-haspopup="true"
    aria-label={t('Notifications')}
  >
    <div class="icon-wrapper">
      <svg class="bell-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path
          stroke-linecap="round"
          stroke-linejoin="round"
          stroke-width="2"
          d="M15 17h5l-1.405-1.405A2.032 2.032 0 0118 14.158V11a6.002 6.002 0 00-4-5.659V5a2 2 0 10-4 0v.341C7.67 6.165 6 8.388 6 11v3.159c0 .538-.214 1.055-.595 1.436L4 17h5m6 0v1a3 3 0 11-6 0v-1m6 0H9"
        />
      </svg>
      {#if unreadCount > 0}
        <span class="notification-badge">
          {unreadCount > 99 ? '99+' : unreadCount}
        </span>
      {/if}
    </div>
    {#if !collapsed}
      <span class="trigger-label">{t('Notifications')}</span>
    {/if}
  </button>

  {#if isOpen}
    <div
      class="dropdown-menu"
      class:collapsed
      transition:fly={{ y: -10, duration: 200 }}
    >
      <div class="dropdown-header">
        <h3 class="header-title">{t('Notifications')}</h3>
        <div class="header-actions">
          {#if unreadCount > 0}
            <button class="action-btn" on:click={markAllAsRead} title={t('Mark all as read')}>
              <svg fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  stroke-width="2"
                  d="M5 13l4 4L19 7"
                />
              </svg>
            </button>
          {/if}
        </div>
      </div>

      <div class="tabs">
        <button
          class="tab"
          class:active={activeTab === 'all'}
          on:click={() => (activeTab = 'all')}
        >
          {t('All')}
          <span class="tab-count">{notifications.length}</span>
        </button>
        <button
          class="tab"
          class:active={activeTab === 'unread'}
          on:click={() => (activeTab = 'unread')}
        >
          {t('Unread')}
          <span class="tab-count">{unreadCount}</span>
        </button>
      </div>

      <div class="notifications-list">
        {#if error}
          <p class="notification-error" role="alert">{error}</p>
        {/if}
        {#if filteredNotifications.length === 0}
          <div class="empty-state">
            <svg class="empty-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                stroke-width="2"
                d="M15 17h5l-1.405-1.405A2.032 2.032 0 0118 14.158V11a6.002 6.002 0 00-4-5.659V5a2 2 0 10-4 0v.341C7.67 6.165 6 8.388 6 11v3.159c0 .538-.214 1.055-.595 1.436L4 17h5m6 0v1a3 3 0 11-6 0v-1m6 0H9"
              />
            </svg>
            <p class="empty-text">
              {activeTab === 'unread' ? t('No unread notifications') : t('No notifications')}
            </p>
          </div>
        {:else}
          {#each filteredNotifications as notification (notification.id)}
            <div
              class="notification-item"
              class:unread={!notification.read}
              transition:fly={{ y: -10, duration: 200 }}
            >
              <div class="notification-icon {getColorForType(notification.type)}">
                <svg fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    stroke-width="2"
                    d={getIconForType(notification.type)}
                  />
                </svg>
              </div>
              <div class="notification-content">
                <div class="notification-header">
                  <h4 class="notification-title">{notification.title}</h4>
                  <span class="notification-time">{formatTime(notification.timestamp)}</span>
                </div>
                <p class="notification-message">{notification.message}</p>
                {#if notification.url}
                  <a
                    href={notification.url}
                    class="notification-action"
                    on:click={() => { markAsRead(notification.id); closeDropdown(); }}
                  >
                    {t('View →')}
                  </a>
                {/if}
              </div>
              <div class="notification-actions">
                {#if !notification.read}
                  <button
                    class="action-btn small"
                    on:click={() => markAsRead(notification.id)}
                    title={t('Mark as read')}
                  >
                    <svg fill="none" stroke="currentColor" viewBox="0 0 24 24">
                      <path
                        stroke-linecap="round"
                        stroke-linejoin="round"
                        stroke-width="2"
                        d="M5 13l4 4L19 7"
                      />
                    </svg>
                  </button>
                {/if}
              </div>
            </div>
          {/each}
        {/if}
      </div>
    </div>
  {/if}
</div>

<style>
  .notification-center {
    position: relative;
  }

  .notification-trigger {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    width: 100%;
    padding: 0.625rem 0.75rem;
    border: none;
    background: transparent;
    border-radius: 0.375rem;
    cursor: pointer;
    transition: all 0.2s ease;
    color: rgba(255, 255, 255, 0.7);
    text-align: left;
  }

  .notification-trigger:hover {
    background: rgba(255, 255, 255, 0.1);
    color: white;
  }

  .notification-trigger.collapsed {
    justify-content: center;
    padding: 0.625rem;
  }

  .icon-wrapper {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .bell-icon {
    width: 1.25rem;
    height: 1.25rem;
  }

  .notification-badge {
    position: absolute;
    top: -6px;
    right: -6px;
    min-width: 18px;
    height: 18px;
    padding: 0 5px;
    background: #ef4444;
    color: white;
    font-size: 0.6875rem;
    font-weight: 600;
    border-radius: 9px;
    display: flex;
    align-items: center;
    justify-content: center;
    border: 2px solid #1e293b;
  }

  .trigger-label {
    font-size: 0.8125rem;
    font-weight: 500;
  }

  .dropdown-menu {
    position: absolute;
    bottom: 100%;
    left: 0;
    right: 0;
    margin-bottom: 0.5rem;
    background: white;
    border-radius: 0.75rem;
    box-shadow:
      0 10px 15px -3px rgba(0, 0, 0, 0.1),
      0 4px 6px -2px rgba(0, 0, 0, 0.05);
    border: 1px solid #e5e7eb;
    overflow: hidden;
    z-index: 1000;
    min-width: 360px;
    max-height: 500px;
    display: flex;
    flex-direction: column;
  }

  .dropdown-menu.collapsed {
    left: 0;
    right: auto;
    min-width: 380px;
  }

  .dropdown-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 1rem;
    border-bottom: 1px solid #e5e7eb;
  }

  .header-title {
    font-size: 1rem;
    font-weight: 600;
    color: #111827;
    margin: 0;
  }

  .header-actions {
    display: flex;
    gap: 0.25rem;
  }

  .action-btn {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 2rem;
    height: 2rem;
    padding: 0;
    border: none;
    background: transparent;
    border-radius: 0.375rem;
    cursor: pointer;
    color: #6b7280;
    transition: all 0.2s ease;
  }

  .action-btn:hover {
    background: #f3f4f6;
    color: #374151;
  }

  .action-btn svg {
    width: 1.25rem;
    height: 1.25rem;
  }

  .action-btn.small {
    width: 1.5rem;
    height: 1.5rem;
  }

  .action-btn.small svg {
    width: 1rem;
    height: 1rem;
  }

  .tabs {
    display: flex;
    gap: 0.5rem;
    padding: 0.75rem 1rem;
    border-bottom: 1px solid #e5e7eb;
    background: #f9fafb;
  }

  .tab {
    display: flex;
    align-items: center;
    gap: 0.375rem;
    padding: 0.375rem 0.75rem;
    border: none;
    background: transparent;
    border-radius: 9999px;
    cursor: pointer;
    font-size: 0.875rem;
    font-weight: 500;
    color: #6b7280;
    transition: all 0.2s ease;
  }

  .tab:hover {
    background: #e5e7eb;
    color: #374151;
  }

  .tab.active {
    background: #3b82f6;
    color: white;
  }

  .tab-count {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 1.25rem;
    height: 1.25rem;
    padding: 0 0.375rem;
    background: currentColor;
    color: inherit;
    font-size: 0.75rem;
    font-weight: 600;
    border-radius: 9999px;
    opacity: 0.8;
  }

  .notifications-list {
    flex: 1;
    overflow-y: auto;
    max-height: 320px;
  }

  .empty-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem 1rem;
    text-align: center;
  }

  .empty-icon {
    width: 3rem;
    height: 3rem;
    color: #d1d5db;
    margin-bottom: 0.75rem;
  }

  .empty-text {
    font-size: 0.875rem;
    color: #6b7280;
    margin: 0;
  }

  .notification-error {
    padding: 0.75rem 1rem;
    margin: 0;
    font-size: 0.8125rem;
    color: #dc2626;
  }

  .notification-item {
    display: flex;
    gap: 0.75rem;
    padding: 1rem;
    border-bottom: 1px solid #f3f4f6;
    transition: background 0.2s ease;
  }

  .notification-item:hover {
    background: #f9fafb;
  }

  .notification-item.unread {
    background: #eff6ff;
  }

  .notification-item.unread:hover {
    background: #dbeafe;
  }

  .notification-icon {
    flex-shrink: 0;
    width: 2rem;
    height: 2rem;
    border-radius: 0.5rem;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .notification-icon svg {
    width: 1.25rem;
    height: 1.25rem;
  }

  .notification-content {
    flex: 1;
    min-width: 0;
  }

  .notification-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    margin-bottom: 0.25rem;
  }

  .notification-title {
    font-size: 0.875rem;
    font-weight: 600;
    color: #111827;
    margin: 0;
  }

  .notification-time {
    font-size: 0.75rem;
    color: #9ca3af;
    flex-shrink: 0;
  }

  .notification-message {
    font-size: 0.8125rem;
    color: #6b7280;
    margin: 0 0 0.5rem 0;
    line-height: 1.4;
  }

  .notification-action {
    font-size: 0.8125rem;
    font-weight: 500;
    color: #3b82f6;
    text-decoration: none;
  }

  .notification-action:hover {
    text-decoration: underline;
  }

  .notification-actions {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    opacity: 0;
    transition: opacity 0.2s ease;
  }

  .notification-item:hover .notification-actions {
    opacity: 1;
  }

  @media (max-width: 768px) {
    .trigger-label {
      display: none;
    }

    .notification-trigger {
      justify-content: center;
      padding: 0.625rem;
    }

    .dropdown-menu {
      left: 0;
      right: auto;
      min-width: 360px;
    }
  }
</style>
