<script lang="ts">
  import { mayOpen } from '$lib/router/permissions';
  import { locale, t } from '$lib/i18n';
  import { onMount } from 'svelte';
  import BarChart from '$lib/shared/components/display/charts/BarChart.svelte';
  import LineChart from '$lib/shared/components/display/charts/LineChart.svelte';
  import DonutChart from '$lib/shared/components/display/charts/DonutChart.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { getRevenueTimeSeries, getSales, type RevenueTimeSeries, type SalesReport } from '$lib/shared/api/analytics';

  const COLORS = ['#1b7a7b', '#e0a526', '#3a72b2', '#c2453b', '#8aa83a', '#7b8a85'];

  let sales: SalesReport | null = null;
  let revenue: RevenueTimeSeries | null = null;
  let months = '6';
  let loading = true;
  let error = '';

  /** Dates come without a time, so they are read as UTC. */
  const dayLabel = (date: string, options: Intl.DateTimeFormatOptions) => new Date(date).toLocaleDateString(locale, { ...options, timeZone: 'UTC' });

  $: revenueData = (revenue?.current ?? []).slice(-Number(months)).map((point) => ({ label: dayLabel(point.date, { month: 'short' }), value: point.value }));
  $: orderSeries = [
    { name: t('Orders created'), data: (sales?.orders ?? []).map((day) => ({ x: dayLabel(day.date, { month: 'short', day: 'numeric' }), y: day.created })), color: '#1b7a7b' },
    { name: t('Orders delivered'), data: (sales?.orders ?? []).map((day) => ({ x: dayLabel(day.date, { month: 'short', day: 'numeric' }), y: day.delivered })), color: '#e0a526' }
  ];
  $: categories = topCategories(sales?.categories ?? []);
  $: stock = sales && [
    { label: t('In Stock'), value: sales.stock.available, color: '#1b7a7b' },
    { label: t('Low Stock'), value: sales.stock.low, color: '#e0a526' },
    { label: t('Out of Stock'), value: sales.stock.out, color: '#c2453b' }
  ].filter((slice) => slice.value > 0);
  $: products = sales?.products ?? [];

  /** The largest categories, with the rest as one slice. */
  function topCategories(all: SalesReport['categories']) {
    const slices = all.filter((c) => c.amount > 0).map((c) => ({ label: c.category, value: c.amount }));
    const rest = slices.slice(COLORS.length - 1).reduce((sum, slice) => sum + slice.value, 0);
    const shown = slices.length > COLORS.length ? [...slices.slice(0, COLORS.length - 1), { label: t('All others'), value: Math.round(rest * 100) / 100 }] : slices;
    return shown.map((slice, i) => ({ ...slice, color: COLORS[i] }));
  }

  onMount(async () => {
    try {
      [sales, revenue] = await Promise.all([getSales('month'), getRevenueTimeSeries('monthly')]);
    } catch (err) {
      error = errorMessage(err, t('Failed to load the charts'));
    } finally {
      loading = false;
    }
  });
</script>

{#if error}
  <Alert variant="error">{error}</Alert>
{:else}
  <div class="widgets-grid">
    <div class="widget widget-full">
      <Card>
        <div class="widget-header">
          <div>
            <h3 class="widget-title">{t('Revenue')}</h3>
            <p class="widget-subtitle">{t('Payments received per month, less refunds')}</p>
          </div>
          <select class="period-select" bind:value={months} aria-label={t('Period')}>
            <option value="6">{t('Last 6 months')}</option>
            <option value="12">{t('Last 12 months')}</option>
          </select>
        </div>
        {#if loading}
          <div class="skeleton-chart"></div>
        {:else}
          <BarChart data={revenueData} height={280} showValues={true} />
        {/if}
      </Card>
    </div>

    <div class="widget widget-full">
      <Card>
        <div class="widget-header">
          <div>
            <h3 class="widget-title">{t('Orders')}</h3>
            <p class="widget-subtitle">{t('Created and delivered per day, last two weeks')}</p>
          </div>
        </div>
        {#if loading}
          <div class="skeleton-chart"></div>
        {:else}
          <LineChart series={orderSeries} height={280} showGrid={true} />
        {/if}
      </Card>
    </div>

    <div class="widget">
      <Card>
        <div class="widget-header">
          <div>
            <h3 class="widget-title">{t('Sales by Category')}</h3>
            <p class="widget-subtitle">{t('Ordered this month')}</p>
          </div>
        </div>
        {#if loading}
          <div class="skeleton-chart circular"></div>
        {:else if categories.length}
          <DonutChart data={categories} size={240} donutWidth={50} />
        {:else}
          <p class="empty">{t('No sales this month')}</p>
        {/if}
      </Card>
    </div>

    <div class="widget">
      <Card>
        <div class="widget-header">
          <div>
            <h3 class="widget-title">{t('Inventory Status')}</h3>
            <p class="widget-subtitle">{t('Products by current stock')}</p>
          </div>
        </div>
        {#if loading}
          <div class="skeleton-chart circular"></div>
        {:else if stock?.length}
          <DonutChart data={stock} size={240} donutWidth={50} />
        {:else}
          <p class="empty">{t('No products with tracked stock')}</p>
        {/if}
      </Card>
    </div>

    <div class="widget widget-full">
      <Card>
        <div class="widget-header">
          <div>
            <h3 class="widget-title">{t('Top Products')}</h3>
            <p class="widget-subtitle">{t('Most ordered this month')}</p>
          </div>
          {#if $mayOpen('/products')}<a href="/products" class="view-all-link">{t('View all →')}</a>{/if}
        </div>
        {#if loading}
          <div class="skeleton-list">
            {#each Array(5) as _}
              <div class="skeleton-item"></div>
            {/each}
          </div>
        {:else}
          <div class="top-products-list">
            {#each products as product, index}
              <div class="product-item">
                <div class="product-rank">#{index + 1}</div>
                <div class="product-info">
                  <span class="product-name">{product.name}</span>
                  <div class="product-bar">
                    <div class="product-progress" style="width: {(product.quantity / products[0].quantity) * 100}%"></div>
                  </div>
                </div>
                <span class="product-value">{t('{0} sold', product.quantity)}</span>
              </div>
            {:else}
              <p class="empty">{t('No sales this month')}</p>
            {/each}
          </div>
        {/if}
      </Card>
    </div>
  </div>
{/if}

<style>
  .widgets-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr));
    gap: 1.25rem;
  }

  .widget {
    min-width: 0;
  }

  .widget-full {
    grid-column: 1 / -1;
  }

  .widget-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    margin-bottom: 1.25rem;
  }

  .widget-title {
    font-size: 1.125rem;
    font-weight: 700;
    color: var(--ink);
    margin: 0;
  }

  .widget-subtitle {
    font-size: 0.9375rem;
    color: var(--muted);
    margin: 0.25rem 0 0 0;
  }

  .period-select {
    padding: 0.375rem 0.75rem;
    border: 1px solid var(--line-strong);
    border-radius: 0.375rem;
    font-size: 0.9375rem;
    color: var(--ink-soft);
    background: var(--surface);
    cursor: pointer;
  }

  .period-select:focus {
    outline: none;
    border-color: var(--color-primary-500);
    box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.1);
  }

  .view-all-link {
    font-size: 0.9375rem;
    font-weight: 500;
    color: var(--color-primary-500);
    text-decoration: none;
  }

  .view-all-link:hover {
    text-decoration: underline;
  }

  .empty {
    padding: 2rem 0;
    text-align: center;
    color: var(--muted);
  }

  .skeleton-chart {
    height: 280px;
    background: linear-gradient(90deg, var(--sunken) 25%, var(--line) 50%, var(--sunken) 75%);
    background-size: 200% 100%;
    animation: shimmer 1.5s infinite;
    border-radius: 0.5rem;
  }

  .skeleton-chart.circular {
    width: 240px;
    height: 240px;
    margin: 0 auto;
    border-radius: 50%;
  }

  .skeleton-list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .skeleton-item {
    height: 48px;
    background: linear-gradient(90deg, var(--sunken) 25%, var(--line) 50%, var(--sunken) 75%);
    background-size: 200% 100%;
    animation: shimmer 1.5s infinite;
    border-radius: 0.375rem;
  }

  @keyframes shimmer {
    0% {
      background-position: 200% 0;
    }
    100% {
      background-position: -200% 0;
    }
  }

  /* Top products list */
  .top-products-list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .product-item {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.75rem;
    background: var(--sunken);
    border-radius: 0.5rem;
    transition: background 0.2s ease;
  }

  .product-item:hover {
    background: var(--sunken);
  }

  .product-rank {
    width: 2rem;
    height: 2rem;
    display: flex;
    align-items: center;
    justify-content: center;
    background: var(--line);
    border-radius: 0.375rem;
    font-size: 0.9375rem;
    font-weight: 600;
    color: var(--ink-soft);
    flex-shrink: 0;
  }

  .product-item:first-child .product-rank {
    background: linear-gradient(135deg, #fbbf24 0%, #e0a526 100%);
    color: white;
  }

  .product-item:nth-child(2) .product-rank {
    background: linear-gradient(135deg, var(--color-gray-400) 0%, var(--color-gray-500) 100%);
    color: white;
  }

  .product-item:nth-child(3) .product-rank {
    background: linear-gradient(135deg, #b45309 0%, #92400e 100%);
    color: white;
  }

  .product-info {
    flex: 1;
    min-width: 0;
  }

  .product-name {
    display: block;
    font-size: 0.9375rem;
    font-weight: 500;
    color: var(--ink);
    margin-bottom: 0.375rem;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .product-bar {
    height: 4px;
    background: var(--line);
    border-radius: 2px;
    overflow: hidden;
  }

  .product-progress {
    height: 100%;
    background: linear-gradient(90deg, var(--color-primary-500) 0%, var(--color-primary-600) 100%);
    border-radius: 2px;
    transition: width 0.5s ease;
  }

  .product-value {
    font-size: 0.9375rem;
    font-weight: 500;
    color: var(--muted);
    flex-shrink: 0;
  }

  @media (max-width: 1024px) {
    .widgets-grid {
      grid-template-columns: minmax(0, 1fr);
    }

    .widget-full {
      grid-column: span 1;
    }

    .widget-full {
      grid-column: span 1;
    }

  }

  @media (max-width: 640px) {
    .widget-header {
      flex-direction: column;
      gap: 0.75rem;
    }

    .widget-actions {
      width: 100%;
    }

    .period-select {
      width: 100%;
    }

  }
</style>
