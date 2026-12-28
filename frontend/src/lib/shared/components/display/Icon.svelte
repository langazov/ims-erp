<script lang="ts" module>
  import {
    ArrowLeftRight, Blocks, Boxes, Circle, Clock, CreditCard, FileChartColumn, FileText, Files, FolderKanban, Image, Inbox, Landmark, LayoutDashboard,
    Paperclip, Receipt, Settings, ShoppingCart, Tag, TriangleAlert, Truck, UserCog, UserRound, UsersRound, Wallet, Warehouse
  } from 'lucide-svelte';

  /** One picture for each kind of record, the same in the menu, the search and the activity list. */
  const icons = {
    dashboard: LayoutDashboard, menu: Blocks, clients: UsersRound, users: UserCog, products: Tag, inventory: Boxes, warehouse: Warehouse,
    orders: ShoppingCart, invoices: Receipt, payments: CreditCard, bank: Landmark, bills: Inbox, suppliers: Truck, time: Clock, documents: Files, settings: Settings,
    projects: FolderKanban, positions: UserRound, operation: ArrowLeftRight, money: Wallet, warning: TriangleAlert,
    text: FileText, chart: FileChartColumn, image: Image, file: Paperclip, other: Circle
  };
  export type IconName = keyof typeof icons;
</script>

<script lang="ts">
  let { name, size = 20, class: className = '' }: { name: string; size?: number; class?: string } = $props();
  const Picture = $derived(icons[name as IconName] ?? icons.other);
</script>

<Picture {size} strokeWidth={1.75} class="shrink-0 {className}" aria-hidden="true" />
