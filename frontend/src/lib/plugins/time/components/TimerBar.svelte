<script lang="ts">
  import { t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Checkbox from '$lib/shared/components/forms/Checkbox.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { discardTimer, getTimer, startTimer, stopTimer, type Timer } from '$lib/shared/api/time';
  import { dateOf, duration } from '../display';

  let { places, place = $bindable(''), onstopped }: { places: { value: string; label: string }[]; place?: string; onstopped: () => void } = $props();

  let running = $state(false);
  let started = $state(0); // on the clock of this browser
  let seconds = $state(0);
  let description = $state('');
  let billable = $state(true);
  let busy = $state(false);
  let error = $state('');
  const clock = $derived(`${duration(Math.floor(seconds / 60))}:${String(seconds % 60).padStart(2, '0')}`);

  function show(timer: Timer) {
    place = `${timer.projectId}/${timer.positionId}`;
    [description, billable, seconds] = [timer.description, timer.billable, timer.seconds];
    started = Date.now() - timer.seconds * 1000;
    running = true;
  }

  function clear() {
    [running, seconds, description, billable] = [false, 0, '', true];
  }

  onMount(() => {
    getTimer().then((timer) => timer && show(timer)).catch((err) => (error = errorMessage(err, t('The timer could not be loaded'))));
    const interval = setInterval(() => {
      if (running) seconds = Math.max(Math.floor((Date.now() - started) / 1000), 0);
    }, 1000);
    return () => clearInterval(interval);
  });

  async function run(action: () => Promise<void>) {
    busy = true;
    error = '';
    try {
      await action();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  const start = () =>
    run(async () => {
      const [projectId, positionId] = place.split('/');
      show(await startTimer({ projectId, positionId, description, billable }));
    });

  const stop = () =>
    run(async () => {
      await stopTimer(dateOf(started), description);
      clear();
      onstopped();
    });

  const discard = () =>
    run(async () => {
      await discardTimer();
      clear();
    });
</script>

<Card>
  {#if error}<div class="mb-3"><Alert variant="error">{error}</Alert></div>{/if}
  <div class="flex flex-wrap items-end gap-3">
    <div class="min-w-60 flex-1"><Select id="timerPlace" label={t('Project and position')} options={places} bind:value={place} placeholder={t('Choose a project')} disabled={running} /></div>
    <div class="min-w-60 flex-1"><Input id="timerDescription" label={t('What are you working on?')} bind:value={description} /></div>
    <div class="pb-2.5"><Checkbox id="timerBillable" label={t('Billable')} bind:checked={billable} disabled={running} /></div>
    <span class="pb-2 font-mono text-xl text-gray-900 dark:text-white" role="timer" aria-label={t('Running time')}>{clock}</span>
    {#if running}
      <Button variant="danger" loading={busy} on:click={stop}>{t('Stop')}</Button>
      <Button variant="ghost" disabled={busy} on:click={discard}>{t('Discard')}</Button>
    {:else}
      <Button loading={busy} disabled={!place} on:click={start}>{t('Start Timer')}</Button>
    {/if}
  </div>
</Card>
