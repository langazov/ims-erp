<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getInventory, type InventoryItem } from '$lib/shared/api/inventory';

  /** The chosen stock record. */
  export let item: InventoryItem | null = null;
  export let error = '';

  let search = '';
  let items: InventoryItem[] = [];
  let itemId = item?.id ?? '';
  let loadError = '';
  let timer: ReturnType<typeof setTimeout>;
  let latest = 0;

  async function load() {
    const request = ++latest;
    try {
      const result = await getInventory({ search: search.trim(), pageSize: 50 });
      if (request !== latest) return;
      items = result.data;
      loadError = '';
      if (!items.some((i) => i.id === itemId)) {
        itemId = '';
        item = null;
      }
    } catch (err) {
      loadError = errorMessage(err, 'Failed to load stock');
    }
  }

  function searchSoon() {
    clearTimeout(timer);
    timer = setTimeout(load, 300);
  }

  $: options = items.map((i) => ({
    value: i.id,
    label: `${i.sku} · ${i.productName} · ${i.warehouseName}${i.location ? ` ${i.location}` : ''} (${i.availableQuantity} of ${i.quantity} available)`
  }));

  onMount(load);
  onDestroy(() => clearTimeout(timer));
</script>

<Input id="itemSearch" label="Find product" type="search" placeholder="SKU or name" bind:value={search} on:input={searchSoon} />
<Select
  id="stockItem"
  label="Stock item"
  required
  {options}
  bind:value={itemId}
  placeholder={items.length ? 'Select a stock item' : 'No stock found'}
  error={error || loadError}
  on:change={() => (item = items.find((i) => i.id === itemId) ?? null)}
/>
