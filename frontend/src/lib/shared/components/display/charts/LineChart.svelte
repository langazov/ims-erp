<script lang="ts">
  import { locale, t } from '$lib/i18n';
  import { cn } from '$lib/shared/utils/helpers';

  interface DataPoint {
    x: string | number;
    y: number;
  }

  interface LineSeries {
    name: string;
    data: DataPoint[];
    color?: string;
  }

  export let series: LineSeries[] = [];
  export let title: string = '';
  export let height: number = 300;
  export let showGrid: boolean = true;
  export let showLegend: boolean = true;
  export let className: string = '';

  const padding = { top: 20, right: 20, bottom: 40, left: 60 };

  $: allYValues = series.flatMap(s => s.data.map(d => d.y));
  $: minY = Math.min(...allYValues, 0);
  $: yStep = roundStep((Math.max(...allYValues, 1) - minY) / 4);
  $: yRange = yStep * 4;
  $: maxY = minY + yRange;

  $: allXValues = series.flatMap(s => s.data.map(d => d.x));
  $: xLabels = [...new Set(allXValues)];
  // Leave labels out when there is no room for all of them
  $: labelEvery = Math.ceil(xLabels.length / Math.max(1, Math.floor((width - padding.left - padding.right) / 60)));

  let width = 400;

  /** The next round number (1, 2, 5, 10, 20...), so that the scale has whole numbers. */
  function roundStep(step: number): number {
    if (step <= 1) return 1;
    const power = 10 ** Math.floor(Math.log10(step));
    return ([1, 2, 5, 10].find((n) => n * power >= step) ?? 10) * power;
  }

  function getYPosition(value: number, minY: number, yRange: number): number {
    return padding.top + (1 - (value - minY) / yRange) * (height - padding.top - padding.bottom);
  }

  function getXPosition(index: number, width: number): number {
    return padding.left + (index / (xLabels.length - 1 || 1)) * (width - padding.left - padding.right);
  }

  function generatePath(data: DataPoint[], width: number, minY: number, yRange: number): string {
    if (data.length === 0) return '';
    
    const points = data.map((d, i) => {
      const xIndex = xLabels.indexOf(d.x);
      const x = getXPosition(xIndex, width);
      const y = getYPosition(d.y, minY, yRange);
      return `${x},${y}`;
    });

    return `M ${points.join(' L ')}`;
  }

  const defaultColors = [
    '#3b82f6',
    '#10b981',
    '#f59e0b',
    '#ef4444',
    '#8b5cf6',
    '#ec4899',
    '#06b6d4',
    '#f97316',
  ];

  function getColor(index: number, customColor?: string): string {
    if (customColor) return customColor;
    return defaultColors[index % defaultColors.length];
  }
</script>

<div class={cn('bg-white dark:bg-gray-800 rounded-lg shadow p-6', className)}>
  {#if title}
    <h3 class="text-lg font-semibold text-gray-900 dark:text-white mb-4">{title}</h3>
  {/if}

  <div class="relative" style="height: {height}px;" bind:clientWidth={width}>
    {#if series.length === 0 || series.every(s => s.data.length === 0)}
      <div class="flex items-center justify-center h-full text-gray-500 dark:text-gray-400">
        {t('No data available')}
      </div>
    {:else}
      <svg class="w-full h-full" viewBox="0 0 {width} {height}">
        <!-- Grid Lines -->
        {#if showGrid}
          {#each Array(5) as _, i}
            {@const y = padding.top + (i / 4) * (height - padding.top - padding.bottom)}
            {@const value = maxY - (i / 4) * yRange}
            <line
              x1={padding.left}
              y1={y}
              x2={width - padding.right}
              y2={y}
              stroke="#e5e7eb"
              stroke-dasharray="4"
            />
            <text
              x={padding.left - 10}
              y={y + 4}
              text-anchor="end"
              class="text-xs fill-gray-500 dark:fill-gray-400"
            >
              {Math.round(value).toLocaleString(locale)}
            </text>
          {/each}
        {/if}

        <!-- X Axis Labels -->
        {#each xLabels as label, i}
          {#if i % labelEvery === 0}
          {@const x = getXPosition(i, width)}
          <text
            x={x}
            y={height - 10}
            text-anchor="middle"
            class="text-xs fill-gray-500 dark:fill-gray-400"
          >
            {label}
          </text>
          {/if}
        {/each}

        <!-- Lines -->
        {#each series as s, seriesIndex}
          <path
            d={generatePath(s.data, width, minY, yRange)}
            fill="none"
            stroke={getColor(seriesIndex, s.color)}
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
          
          <!-- Data Points -->
          {#each s.data as point}
            {@const xIndex = xLabels.indexOf(point.x)}
            {@const x = getXPosition(xIndex, width)}
            {@const y = getYPosition(point.y, minY, yRange)}
            <circle
              cx={x}
              cy={y}
              r="4"
              fill={getColor(seriesIndex, s.color)}
              class="hover:r-6 transition-all"
            />
          {/each}
        {/each}
      </svg>
    {/if}
  </div>

  <!-- Legend -->
  {#if showLegend && series.length > 0}
    <div class="flex flex-wrap justify-center gap-4 mt-4">
      {#each series as s, i}
        <div class="flex items-center gap-2">
          <div
            class="w-3 h-3 rounded-full"
            style="background-color: {getColor(i, s.color)}"
          ></div>
          <span class="text-sm text-gray-600 dark:text-gray-400">{s.name}</span>
        </div>
      {/each}
    </div>
  {/if}
</div>

