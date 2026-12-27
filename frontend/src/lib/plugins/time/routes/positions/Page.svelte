<script lang="ts">
  import { decimal, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { createPosition, deletePosition, getPositions, updatePosition, type Position } from '$lib/shared/api/time';
  import TimeNav from '../../components/TimeNav.svelte';
  import { canManage } from '../../display';

  let positions: Position[] = $state([]);
  let editing = $state('');
  let name = $state('');
  let rate = $state<string | number>('');
  let error = $state('');
  let loading = $state(true);
  let busy = $state(false);

  async function load() {
    try {
      positions = await getPositions();
    } catch (err) {
      error = errorMessage(err, t('The positions could not be loaded'));
    } finally {
      loading = false;
    }
  }

  function edit(position?: Position) {
    [editing, name, rate, error] = [position?.id ?? '', position?.name ?? '', position?.rate ?? '', ''];
  }

  async function run(action: () => Promise<unknown>) {
    busy = true;
    error = '';
    try {
      await action();
      edit();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
    await load();
  }

  function save(event: Event) {
    event.preventDefault();
    const input = { name: name.trim(), rate: Number(rate) || 0 };
    void run(() => (editing ? updatePosition(editing, input) : createPosition(input)));
  }

  onMount(load);
</script>

<svelte:head><title>{t('Positions')} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-6xl flex-col gap-6 p-6">
  <div>
    <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Positions')}</h1>
    <p class="text-sm text-gray-500 dark:text-gray-400">{t('The rate is suggested when you add someone to a project. Each project can use its own rates.')}</p>
  </div>
  <TimeNav />
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if $canManage}
    <Card>
      <form class="flex flex-wrap items-end gap-3" onsubmit={save}>
        <div class="min-w-60 flex-1"><Input id="positionName" label={t('Name')} required bind:value={name} placeholder={t('e.g. Senior Developer')} /></div>
        <div class="w-40"><Input id="positionRate" label={t('Rate per hour')} type="number" inputmode="decimal" bind:value={rate} /></div>
        <Button type="submit" loading={busy}>{editing ? t('Save') : t('Add Position')}</Button>
        {#if editing}<Button variant="secondary" on:click={() => edit()}>{t('Cancel')}</Button>{/if}
      </form>
    </Card>
  {/if}
  <Card>
    <ul class="divide-y divide-gray-100 text-sm dark:divide-gray-700">
      {#each positions as position (position.id)}
        <li class="flex items-center gap-4 py-3">
          <span class="flex-1 font-medium text-gray-900 dark:text-white">{position.name}</span>
          <span class="text-gray-600 dark:text-gray-300">{decimal(position.rate ?? 0)}</span>
          {#if $canManage}
            <button class="text-primary-600 hover:underline" onclick={() => edit(position)}>{t('Edit')}</button>
            <button class="text-red-600 hover:underline" disabled={busy} onclick={() => run(() => deletePosition(position.id))}>{t('Delete')}</button>
          {/if}
        </li>
      {:else}
        <li class="py-6 text-center text-gray-500">{loading ? t('Loading…') : t('No positions yet')}</li>
      {/each}
    </ul>
  </Card>
</div>
