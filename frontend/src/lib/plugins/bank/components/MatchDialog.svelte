<script lang="ts">
  import { untrack } from 'svelte';
  import { t } from '$lib/i18n';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Link from '$lib/shared/components/display/Link.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { addMatch, getSuggestions, undoMatch, type BankLine, type BankSuggestion } from '$lib/shared/api/bank';
  import { latest } from '$lib/shared/utils/latest';
  import { categories, day, link, money, reasons, target } from '../display';

  let { line = $bindable(), onchange }: { line: BankLine | null; onchange: (line: BankLine) => void } = $props();

  const newest = latest();
  const options = Object.entries(categories).map(([value, label]) => ({ value, label }));
  let suggestions: BankSuggestion[] = $state([]);
  let loading = $state(true);
  let busy = $state('');
  let error = $state('');
  let search = $state('');
  let amount = $state('');
  let category = $state('');
  let note = $state('');

  async function load(id: string) {
    loading = true;
    try {
      suggestions = await newest(getSuggestions(id, search.trim()));
    } catch (err) {
      error = errorMessage(err, t('The suggestions could not be loaded'));
    } finally {
      loading = false;
    }
  }

  async function run(key: string, change: (id: string) => Promise<BankLine>) {
    if (!line || busy) return;
    busy = key;
    error = '';
    try {
      line = await change(line.id);
      search = amount = category = note = '';
      onchange(line);
    } catch (err) {
      error = errorMessage(err, t('The transaction could not be changed'));
    } finally {
      busy = '';
    }
    await load(line.id);
  }

  const part = () => (Number(amount) > 0 ? Number(amount) : undefined);
  const match = (s: BankSuggestion) =>
    run(s.targetId ?? s.category, (id) => addMatch(id, s.targetId ? { kind: s.kind, targetId: s.targetId, amount: s.kind === 'invoice' ? part() : undefined } : { kind: s.kind, category: s.category }));

  const id = $derived(line?.id);
  $effect(() => {
    if (!id) return;
    untrack(() => {
      error = search = amount = category = note = '';
      suggestions = [];
      void load(id);
    });
  });
</script>

{#if line}
  {@const current = line}
  <Modal open size="lg" title={t('Match transaction')} on:close={() => (line = null)}>
    <div class="flex flex-col gap-4 text-sm text-gray-700 dark:text-gray-300">
      <div>
        <p class="text-lg font-semibold">{money(current.amount, current.currency)} · {day(current.bookedOn)}</p>
        <p>{current.name || '—'}</p>
        <p class="break-words text-gray-500 dark:text-gray-400">{current.text}</p>
      </div>
      {#if error}<Alert variant="error">{error}</Alert>{/if}

      {#if current.matches.length}
        <ul class="flex flex-col gap-2">
          {#each current.matches as m (m.id)}
            <li class="flex flex-wrap items-center justify-between gap-2">
              <span class="min-w-0 break-words">
                {#if link(m)}<Link class="font-medium text-primary-600 hover:underline" href={link(m)}>{target(m)}</Link>{:else}{target(m)}{/if}
                · {money(m.amount, current.currency)}
                {#if m.note}<span class="text-gray-500 dark:text-gray-400">· {m.note}</span>{/if}
                {#if m.automatic}<Badge variant="blue">{t('Automatic')}</Badge>{/if}
              </span>
              <Button size="sm" variant="secondary" needs="bank:match" loading={busy === m.id} on:click={() => run(m.id, (id) => undoMatch(id, m.id))}>{t('Undo match')}</Button>
            </li>
          {/each}
        </ul>
      {/if}

      {#if current.done}
        <Alert variant="success">{t('This transaction is fully matched.')}</Alert>
      {:else}
        <p class="font-medium">{t('Still open: {0}', money(current.open, current.currency))}</p>
        <form class="flex flex-wrap items-end gap-3" onsubmit={(event) => { event.preventDefault(); load(current.id); }}>
          <div class="min-w-0 flex-1"><Input id="match-search" type="search" label={t('Search')} placeholder={t('Number or name')} bind:value={search} /></div>
          <Button type="submit" variant="secondary">{t('Search')}</Button>
        </form>
        {#if loading}
          <div class="flex justify-center py-4"><Spinner /></div>
        {:else}
          <ul class="flex flex-col divide-y divide-gray-200 dark:divide-gray-700">
            {#each suggestions as s (s.kind + (s.targetId ?? s.category))}
              <li class="flex flex-wrap items-center justify-between gap-2 py-2">
                <div class="min-w-0">
                  <p class="break-words font-medium">{target(s)}{s.party ? ` · ${s.party}` : ''}</p>
                  <p class="text-gray-500 dark:text-gray-400">{day(s.date)} · {money(s.due, current.currency)}{#each reasons(s) as reason (reason)}{' · '}{reason}{/each}</p>
                </div>
                <Button size="sm" needs="bank:match" loading={busy === (s.targetId ?? s.category)} on:click={() => match(s)}>{t('Match##bank')}</Button>
              </li>
            {:else}
              <li class="py-2 text-gray-500 dark:text-gray-400">{t('Nothing fits. Search by number or name, or choose a category.')}</li>
            {/each}
          </ul>
        {/if}
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <Select id="match-category" label={t('Category')} {options} bind:value={category} />
          <Input id="match-note" label={t('Note')} maxlength={200} bind:value={note} />
          <Input id="match-amount" type="number" label={t('Only a part')} placeholder={String(Math.abs(current.open))} bind:value={amount} />
        </div>
        <div>
          <Button size="sm" variant="secondary" needs="bank:match" disabled={!category} loading={busy === 'category'}
            on:click={() => run('category', (id) => addMatch(id, { kind: 'other', category, note: note.trim(), amount: part() }))}>{t('Save category')}</Button>
        </div>
      {/if}
    </div>
  </Modal>
{/if}
