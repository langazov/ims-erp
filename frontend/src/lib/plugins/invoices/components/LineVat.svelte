<script lang="ts">
  import { unitOptions, vatCategoryOptions, type FormLine } from '../form';

  /** The second row of an invoice line: its unit and, without VAT, the reason why. */
  let { line = $bindable(), columns, disabled = false }: { line: FormLine; columns: number; disabled?: boolean } = $props();
  const untaxed = $derived(!line.taxRate);
  const box =
    'rounded-md border border-gray-200 bg-white px-2 py-1 text-xs text-gray-700 focus:outline-none focus:ring-2 focus:ring-primary-500 disabled:opacity-60 dark:border-gray-600 dark:bg-gray-800 dark:text-gray-200';
</script>

<tr>
  <td colspan={columns} class="pb-3 pl-1">
    <div class="flex flex-wrap items-center gap-3 text-xs text-gray-500 dark:text-gray-400">
      <label class="flex items-center gap-1">
        Unit
        <select class={box} bind:value={line.unitCode} {disabled}>
          {#each unitOptions as unit (unit.value)}<option value={unit.value}>{unit.label}</option>{/each}
        </select>
      </label>
      {#if untaxed}
        <label class="flex items-center gap-1">
          Why no VAT?
          <select class={box} bind:value={line.vatCategory} {disabled}>
            <option value="">Choose a reason</option>
            {#each vatCategoryOptions as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
          </select>
        </label>
        {#if line.vatCategory === 'E'}
          <input class="{box} min-w-64 flex-1" type="text" aria-label="Legal reason for the exemption" placeholder="Legal reason, e.g. Article 132 of Directive 2006/112/EC" bind:value={line.vatReason} {disabled} />
        {/if}
      {/if}
    </div>
  </td>
</tr>
