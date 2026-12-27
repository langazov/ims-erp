<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { plural, server, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getFailedStripeEvents, getStripeStatus, retryStripeEvent, syncStripe, type StripeEvent, type StripeStatus } from '$lib/shared/api/stripe';
  import { toast } from '$lib/shared/stores/toast';
  import { moment } from '$lib/plugins/payments/display';

  let { canManage = false }: { canManage?: boolean } = $props();
  let status: StripeStatus | null = $state(null);
  let failed: StripeEvent[] = $state([]);
  let error = $state('');
  let comparing = $state(false);

  async function load() {
    try {
      status = await getStripeStatus();
      failed = canManage && status.failedEvents > 0 ? (await getFailedStripeEvents()).data : [];
    } catch (err) {
      error = errorMessage(err, t('The state of Stripe could not be loaded'));
    }
  }

  async function compare() {
    comparing = true;
    error = '';
    try {
      status = await syncStripe();
      if (!status.lastSyncError) toast.success(t('Everything agrees with Stripe'));
    } catch (err) {
      error = errorMessage(err);
    } finally {
      comparing = false;
    }
  }

  async function retry(event: StripeEvent) {
    try {
      await retryStripeEvent(event.id);
      failed = failed.filter((other) => other.id !== event.id);
      toast.success(t('It is tried again in a moment'));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  onMount(load);
</script>

<h2 class="mb-1 text-lg font-semibold text-gray-900 dark:text-white">{t('Online payments (Stripe)')}</h2>
{#if error}<div class="my-3"><Alert variant="error">{error}</Alert></div>{/if}
{#if status && !status.connected}
  <p class="text-sm text-gray-600 dark:text-gray-400">{t('Stripe is not connected. Whoever runs the server adds its key to the settings of the payment service.')}</p>
{:else if status}
  <div class="space-y-4 text-sm text-gray-700 dark:text-gray-300">
    <p class="flex gap-2">
      <Badge variant="green" dot>{t('Connected')}</Badge>
      <Badge variant={status.live ? 'blue' : 'yellow'}>{status.live ? t('Real payments') : t('Test mode, no real money')}</Badge>
    </p>
    {#if !status.webhook}
      <Alert variant="warning">{t('The webhook secret is missing, so Stripe cannot report payments. They are only noticed once an hour.')}</Alert>
    {/if}
    <dl class="grid grid-cols-2 gap-y-1 sm:max-w-md">
      <dt>{t('Last message from Stripe')}</dt>
      <dd>{moment(status.lastEventAt)}</dd>
      <dt>{t('Last compared with Stripe')}</dt>
      <dd>{moment(status.lastSyncAt)}</dd>
    </dl>
    {#if status.lastSyncError}<Alert variant="error">{t('The last comparison was not complete: {0}', server(status.lastSyncError))}</Alert>{/if}
    {#if status.openDisputes > 0}
      <Alert variant="warning"><Link class="font-medium underline" href="/payments/disputes">{plural(status.openDisputes, '{0} open dispute', '{0} open disputes')}</Link></Alert>
    {/if}
    {#if failed.length}
      <div>
        <h3 class="mb-2 font-medium">{t('Messages that could not be handled')}</h3>
        <ul class="divide-y divide-gray-100 dark:divide-gray-700">
          {#each failed as event (event.id)}
            <li class="flex items-center justify-between gap-3 py-2">
              <span><span class="font-mono text-xs">{event.type}</span>, {moment(event.createdAt)}<br />{server(event.error)}</span>
              <Button size="sm" variant="secondary" on:click={() => retry(event)}>{t('Try again')}</Button>
            </li>
          {/each}
        </ul>
      </div>
    {/if}
    {#if canManage}<Button variant="secondary" loading={comparing} on:click={compare}>{t('Compare now')}</Button>{/if}
  </div>
{/if}
