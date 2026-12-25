<script lang="ts">
  import { onMount } from 'svelte';
  import { goto, page } from '$lib/router';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import ConfirmModal from '$lib/shared/components/layout/ConfirmModal.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { deleteBill, getBill, getBillXml, payBill, rejectBill, reopenBill, type Bill } from '$lib/shared/api/bills';
  import { toast } from '$lib/shared/stores/toast';
  import { saveFile } from '$lib/shared/utils/files';
  import ApproveForm from '../../components/ApproveForm.svelte';
  import { badge, canApprove, canEdit, day, money, today } from '../../display';

  const id = $page.params.id;
  const sources = { manual: 'Entered by hand', upload: 'Uploaded e-invoice', network: 'Received from the e-invoice network' };
  const credits = { full: 'all VAT deductible', partial: 'VAT partly deductible', none: 'VAT not deductible', '': '' };
  let bill = $state<Bill | null>(null);
  let error = $state('');
  let busy = $state(false);
  let approving = $state(false);
  let rejecting = $state(false);
  let paying = $state(false);
  let deleting = $state(false);
  let reason = $state('');
  let paidAt = $state(today());
  let note = $state('');
  const facts = $derived(!bill ? [] : ([
    ['Supplier VAT number', bill.seller?.vatNumber], ['Issued', day(bill.issueDate)], ['Due', bill.dueDate && day(bill.dueDate)], ['Supplied', bill.supplyDate && day(bill.supplyDate)],
    ['Pay to IBAN', bill.iban], ['BIC', bill.bic], ['Payment reference', bill.paymentReference], ['Purchase order', bill.purchaseOrder], ['Corrects invoice', bill.correctsNumber],
    ['Source', sources[bill.source]], ['Approved', bill.approvedAt && `${day(bill.approvedAt)} by ${bill.approvedBy}`], ['Purchase ledger', bill.vatPeriod && `${bill.vatPeriod}, ${credits[bill.vatCredit]}`],
    ['Paid', bill.paidDate && `${day(bill.paidDate)}${bill.paidNote ? ` (${bill.paidNote})` : ''}`]
  ] as [string, string | null | undefined][]).filter(([, value]) => value));

  onMount(async () => {
    try {
      bill = await getBill(id);
    } catch (err) {
      error = errorMessage(err, 'The bill could not be loaded');
    }
  });

  async function run(step: () => Promise<Bill>, message: string) {
    busy = true;
    error = '';
    try {
      bill = await step();
      toast.success(message);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = rejecting = paying = false;
    }
  }

  async function download() {
    try {
      saveFile(`${bill?.number.replace(/[^\w.-]+/g, '-')}.xml`, await getBillXml(id));
    } catch (err) {
      error = errorMessage(err, 'The e-invoice could not be downloaded');
    }
  }

  async function remove() {
    deleting = false;
    try {
      await deleteBill(id);
      toast.success('Bill deleted');
      goto('/bills');
    } catch (err) {
      error = errorMessage(err, 'The bill could not be deleted');
    }
  }
</script>

<svelte:head><title>Bill {bill?.number ?? ''} | ERP System</title></svelte:head>

<div class="mx-auto flex max-w-4xl flex-col gap-6 p-6">
  <a class="text-sm text-gray-500 hover:text-primary-600" href="/bills">← Back to Bills</a>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if bill}
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div>
        <h1 class="flex items-center gap-3 text-2xl font-bold text-gray-900 dark:text-white">
          {bill.type === 'credit_note' ? 'Credit note' : 'Bill'} {bill.number} <Badge variant={badge(bill).variant}>{badge(bill).label}</Badge>
        </h1>
        <a class="text-primary-600 hover:underline" href="/suppliers/{bill.supplierId}">{bill.seller?.name}</a>
      </div>
      <div class="flex flex-wrap gap-2">
        {#if bill.hasFile}<Button size="sm" variant="secondary" on:click={download}>Download E-Invoice</Button>{/if}
        {#if bill.status === 'received' && bill.source === 'manual' && $canEdit}<Button size="sm" variant="secondary" on:click={() => goto(`/bills/${id}/edit`)}>Edit</Button>{/if}
        {#if $canApprove}
          {#if bill.source === 'manual' && (bill.status === 'received' || bill.status === 'rejected')}<Button size="sm" variant="secondary" on:click={() => (deleting = true)}>Delete</Button>{/if}
          {#if bill.status !== 'received'}<Button size="sm" variant="secondary" disabled={busy} on:click={() => run(() => reopenBill(id), 'Taken back')}>Undo {bill.status === 'paid' ? 'Payment' : bill.status === 'approved' ? 'Approval' : 'Rejection'}</Button>{/if}
          {#if bill.status === 'received' || bill.status === 'approved'}<Button size="sm" variant="danger" on:click={() => (rejecting = true)}>Reject</Button>{/if}
          {#if bill.status === 'received'}<Button size="sm" on:click={() => (approving = true)}>Approve</Button>{/if}
          {#if bill.status === 'approved'}<Button size="sm" on:click={() => (paying = true)}>Mark as Paid</Button>{/if}
        {/if}
      </div>
    </div>
    {#if bill.warnings.length}
      <Alert variant="warning" title="Check before you approve"><ul class="list-disc space-y-1 pl-4">{#each bill.warnings as warning (warning)}<li>{warning}</li>{/each}</ul></Alert>
    {/if}
    {#if bill.rejectReason}<Alert variant="info" title="Rejected">{bill.rejectReason}</Alert>{/if}
    <Card>
      <dl class="grid gap-4 text-sm sm:grid-cols-3">
        {#each facts as [label, value] (label)}
          <div><dt class="text-gray-500 dark:text-gray-400">{label}</dt><dd class="break-words font-medium text-gray-900 dark:text-gray-100">{value}</dd></div>
        {/each}
      </dl>
    </Card>
    <Card>
      <table class="w-full text-sm text-gray-700 dark:text-gray-300">
        <tbody>
          {#each bill.items ?? [] as item, n (n)}
            <tr class="border-b border-gray-100 dark:border-gray-700"><td class="py-2">{item.description}</td><td class="py-2 text-right">{item.quantity} × {item.unitPrice}</td><td class="py-2 text-right">{money(item.total, bill.currency)}</td></tr>
          {/each}
          <tr><td class="py-2 text-right" colspan="2">Total without VAT</td><td class="py-2 text-right">{money(bill.subtotal, bill.currency)}</td></tr>
          {#each bill.vatBreakdown ?? [] as vat, n (n)}
            <tr><td class="py-1 text-right" colspan="2">VAT {vat.rate}% on {money(vat.taxable, bill.currency)}{vat.reason ? ` (${vat.reason})` : ''}</td><td class="py-1 text-right">{money(vat.tax, bill.currency)}</td></tr>
          {/each}
          <tr class="text-lg font-semibold text-gray-900 dark:text-white"><td class="py-2 text-right" colspan="2">Total</td><td class="py-2 text-right">{money(bill.total, bill.currency)}</td></tr>
          {#if bill.payable !== bill.total}<tr><td class="py-1 text-right" colspan="2">To pay</td><td class="py-1 text-right">{money(bill.payable, bill.currency)}</td></tr>{/if}
        </tbody>
      </table>
    </Card>
    {#if bill.notes}<Card><p class="whitespace-pre-line text-sm text-gray-700 dark:text-gray-300">{bill.notes}</p></Card>{/if}
  {/if}
</div>

<Modal bind:open={approving} title="Approve Bill" size="sm">
  {#if bill && approving}<ApproveForm {bill} oncancel={() => (approving = false)} onsaved={(saved) => { bill = saved; approving = false; toast.success('Bill approved'); }} />{/if}
</Modal>

<Modal bind:open={rejecting} title="Reject Bill" size="sm">
  <form class="space-y-4" onsubmit={(event) => { event.preventDefault(); run(() => rejectBill(id, reason), 'Bill rejected'); }}>
    <Input id="rejectReason" label="Reason" bind:value={reason} required helpText="Tell the supplier yourself, no message is sent" />
    <div class="flex justify-end"><Button type="submit" variant="danger" loading={busy}>Reject Bill</Button></div>
  </form>
</Modal>

<Modal bind:open={paying} title="Mark as Paid" size="sm">
  <form class="space-y-4" onsubmit={(event) => { event.preventDefault(); run(() => payBill(id, { paidAt, note }), 'Bill marked as paid'); }}>
    <p class="text-sm text-gray-600 dark:text-gray-400">This only records the payment. Make the transfer in your bank.</p>
    <Input id="paidAt" label="Paid on" type="date" bind:value={paidAt} required />
    <Input id="paidNote" label="Note" bind:value={note} />
    <div class="flex justify-end"><Button type="submit" loading={busy}>Save Payment</Button></div>
  </form>
</Modal>

<ConfirmModal bind:open={deleting} title="Delete Bill" message="Delete bill {bill?.number}?" confirmLabel="Delete" on:confirm={remove} on:cancel={() => (deleting = false)} />
