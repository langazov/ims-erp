<script lang="ts">
  import { mayOpen } from '$lib/router/permissions';
  import { t } from '$lib/i18n';
  import { dateLocale } from '$lib/i18n/dates';
  import { onMount } from 'svelte';
  import StatCard from '$lib/shared/components/display/StatCard.svelte';
  import Skeleton from '$lib/shared/components/display/Skeleton.svelte';
  import ChartWidgets from '$lib/shared/components/dashboard/ChartWidgets.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import { formatDistanceToNow } from 'date-fns';
  import { errorMessage } from '$lib/shared/api';
  import { getActivity, type Activity } from '$lib/shared/api/activity';
  import { getDashboardKPIs, type DashboardKPIs } from '$lib/shared/api/analytics';
  import { activityIcon, activityUrl, describe } from '$lib/shared/utils/activity';
  import { formatCurrency } from '$lib/shared/utils/helpers';
  import { toast } from '$lib/shared/stores/toast';

  let kpisLoading = $state(true);

  let kpis = $state<DashboardKPIs | null>(null);

  let activity = $state<Activity[]>([]);
  let activityLoading = $state(true);

  const quickActions = [
    { label: t('New Client'),  href: '/clients/new',  icon: '👤' },
    { label: t('New Order'),   href: '/orders/new',   icon: '🛒' },
    { label: t('New Invoice'), href: '/invoices/new', icon: '📄' },
    { label: t('New Product'), href: '/products/new', icon: '🏷️' },
  ];

  async function loadKpis() {
    try {
      kpis = await getDashboardKPIs();
    } catch (error) {
      toast.error(errorMessage(error, t('Failed to load dashboard data')));
    } finally {
      kpisLoading = false;
    }
  }

  async function loadActivity() {
    try {
      activity = (await getActivity({ pageSize: 6 })).data;
    } catch (error) {
      toast.error(errorMessage(error, t('Failed to load recent activity')));
    } finally {
      activityLoading = false;
    }
  }

  onMount(() => {
    loadKpis();
    loadActivity();
  });
</script>

<svelte:head>
  <title>{t('Dashboard')} | ERP System</title>
</svelte:head>

<div class="p-6 max-w-screen-xl mx-auto space-y-6">
  <!-- Header -->
  <div>
    <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{t('Dashboard')}</h1>
    <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{t('Welcome back — here\'s what\'s happening today.')}</p>
  </div>

  <!-- KPI Stat Cards -->
  <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
    {#if kpisLoading}
      {#each Array(4) as _}
        <div class="bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 p-6">
          <Skeleton class_="h-4 w-1/2 mb-4" />
          <Skeleton class_="h-8 w-1/3 mb-2" />
          <Skeleton class_="h-3 w-2/3" />
        </div>
      {/each}
    {:else}
      <StatCard
        title={t('Revenue This Month')}
        value={kpis ? formatCurrency(kpis.revenueThisMonth) : '–'}
        change={kpis?.revenueGrowthPct || null}
        changeLabel={t('vs the same days last month')}
        icon="💰"
        iconBg="bg-emerald-100"
        iconColor="text-emerald-600"
        href="/payments"
      >
        {#if kpis}
          <p class="text-xs text-gray-500 mt-1">{t('{0} today', formatCurrency(kpis.revenueToday))}</p>
        {/if}
      </StatCard>
      <StatCard
        title={t('Active Orders')}
        value={kpis?.activeOrders ?? '–'}
        icon="🛒"
        iconBg="bg-blue-100"
        iconColor="text-blue-600"
        href="/orders"
      />
      <StatCard
        title={t('Overdue Invoices')}
        value={kpis?.overdueInvoices ?? '–'}
        icon="⚠️"
        iconBg="bg-amber-100"
        iconColor="text-amber-600"
        href="/invoices?status=overdue"
      />
      <StatCard
        title={t('Low Stock Items')}
        value={kpis?.lowStockItems ?? '–'}
        icon="📦"
        iconBg="bg-red-100"
        iconColor="text-red-600"
        href="/inventory"
      />
    {/if}
  </div>

  <!-- Quick Actions + Recent Activity -->
  <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
    <!-- Quick Actions -->
    <Card>
      <h2 class="text-sm font-semibold text-gray-900 dark:text-white mb-4">{t('Quick Actions')}</h2>
      <div class="grid grid-cols-2 gap-3">
        {#each quickActions.filter((action) => $mayOpen(action.href)) as action}
          <a
            href={action.href}
            class="flex items-center gap-3 p-3 rounded-lg border border-gray-200 dark:border-gray-700 text-gray-700 dark:text-gray-300 hover:bg-gray-50 dark:hover:bg-gray-700 hover:border-gray-300 dark:hover:border-gray-600 transition-colors"
          >
            <span class="text-xl">{action.icon}</span>
            <span class="text-sm font-medium">{action.label}</span>
          </a>
        {/each}
      </div>
    </Card>

    <!-- Recent Activity -->
    <Card>
      <h2 class="text-sm font-semibold text-gray-900 dark:text-white mb-4">{t('Recent Activity')}</h2>
      {#if activityLoading}
        <div class="space-y-3">
          {#each Array(4) as _}
            <Skeleton class_="h-10 w-full" />
          {/each}
        </div>
      {:else}
        <ul class="space-y-3">
          {#each activity as entry (entry.id)}
            {@const url = activityUrl(entry)}
            <li class="flex items-start gap-3 pb-3 border-b border-gray-100 dark:border-gray-700 last:border-0 last:pb-0">
              <span class="mt-0.5 text-base">{activityIcon(entry.module)}</span>
              <div class="min-w-0 flex-1">
                <p class="text-sm text-gray-700 dark:text-gray-300 truncate">
                  {#if url && $mayOpen(url)}<a class="hover:underline" href={url}>{describe(entry)}</a>{:else}{describe(entry)}{/if}
                </p>
                <p class="text-xs text-gray-400 dark:text-gray-500 mt-0.5">
                  {formatDistanceToNow(new Date(entry.createdAt), { addSuffix: true, locale: dateLocale })}{entry.userEmail ? t(' by {0}', entry.userEmail) : ''}
                </p>
              </div>
            </li>
          {:else}
            <li class="text-sm text-gray-500">{t('Nothing has happened yet')}</li>
          {/each}
        </ul>
      {/if}
    </Card>
  </div>

  <!-- Charts -->
  <ChartWidgets />
</div>
