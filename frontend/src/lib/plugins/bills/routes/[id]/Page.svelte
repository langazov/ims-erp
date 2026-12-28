<script lang="ts">
  import { fitTable } from '$lib/shared/actions/fitTable';
  import Link from '$lib/shared/components/display/Link.svelte';
  import { label, server, t } from '$lib/i18n';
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
  import { deleteBill, getBill, getBillXml, payBill, rejectBill, reopenBill, setBillProject, type Bill } from '$lib/shared/api/bills';
  import { toast } from '$lib/shared/stores/toast';
  import { saveFile } from '$lib/shared/utils/files';
  import ProjectLink from '$lib/plugins/time/components/ProjectLink.svelte';
  import ApproveForm from '../../components/ApproveForm.svelte';
  import { badge, canEdit, day, money, today } from '../../display';

  const id = $page.params.id;
  const sources = { manual: t('Entered by hand'), upload: t('Uploaded e-invoice'), network: t('Received from the e-invoice network') };
  const credits = { full: t('all VAT deductible'), partial: t('VAT partly deductible'), none: t('VAT not deductible'), '': '' };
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
    [t('Supplier VAT number'), bill.seller?.vatNumber], [t('Issued'), day(bill.issueDate)], [t('Due'), bill.dueDate && day(bill.dueDate)], [t('Supplied'), bill.supplyDate && day(bill.supplyDate)],
    [t('Pay to IBAN'), bill.iban], ['BIC', bill.bic], [t('Payment reference'), bill.paymentReference], [t('Purchase order'), bill.purchaseOrder], [t('Corrects invoice'), bill.correctsNumber],
    [t('Source'), sources[bill.source]], [t('Approval'), bill.approvedAt && t('{0} by {1}', day(bill.approvedAt), bill.approvedBy)], [t('Purchase ledger'), bill.vatPeriod && `${bill.vatPeriod}, ${credits[bill.vatCredit]}`],
    [t('Paid on'), bill.paidDate && `${day(bill.paidDate)}${bill.paidNote ? ` (${bill.paidNote})` : ''}`]
  ] as [string, string | null | undefined][]).filter(([, value]) => value));

  onMount(async () => {
    try {
      bill = await getBill(id);
    } catch (err) {
      error = errorMessage(err, t('The bill could not be loaded'));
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
      error = errorMessage(err, t('The e-invoice could not be downloaded'));
    }
  }

  async function remove() {
    deleting = false;
    try {
      await deleteBill(id);
      toast.success(t('Bill deleted'));
      goto('/bills');
    } catch (err) {
      error = errorMessage(err, t('The bill could not be deleted'));
    }
  }
</script>

<svelte:head><title>{t('Bill {0}', bill?.number ?? '')} | ERP System</title></svelte:head>

<div class="page-container narrow flex flex-col gap-5">
  <Link class="text-sm text-gray-500 hover:text-primary-600" href="/bills">{t('← Back to Bills')}</Link>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  {#if bill}
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div>
        <h1 class="flex items-center gap-3 text-2xl font-bold text-gray-900 dark:text-white">
          {bill.type === 'credit_note' ? t('Credit note') : t('Bill')} {bill.number} <Badge variant={badge(bill).variant}>{badge(bill).label}</Badge>
        </h1>
        <Link class="text-primary-600 hover:underline" href="/suppliers/{bill.supplierId}">{bill.seller?.name}</Link>
      </div>
      <div class="flex flex-wrap gap-2">
        {#if bill.hasFile}<Button size="sm" variant="secondary" on:click={download}>{t('Download E-Invoice')}</Button>{/if}
        {#if bill.status === 'received' && bill.source === 'manual' && $canEdit}<Button needs="purchase:write" size="sm" variant="secondary" on:click={() => goto(`/bills/${id}/edit`)}>{t('Edit')}</Button>{/if}
          {#if bill.source === 'manual' && (bill.status === 'received' || bill.status === 'rejected')}<Button needs="purchase:delete" size="sm" variant="secondary" on:click={() => (deleting = true)}>{t('Delete')}</Button>{/if}
          {#if bill.status !== 'received'}<Button needs={bill.status === 'paid' ? 'purchase:pay' : 'purchase:approve'} size="sm" variant="secondary" disabled={busy} on:click={() => run(() => reopenBill(id), t('Last step undone'))}>{t('Undo {0}', bill.status === 'paid' ? t('Payment') : bill.status === 'approved' ? t('Approval') : t('Rejection'))}</Button>{/if}
          {#if bill.status === 'received' || bill.status === 'approved'}<Button needs="purchase:approve" size="sm" variant="danger" on:click={() => (rejecting = true)}>{t('Reject')}</Button>{/if}
          {#if bill.status === 'received'}<Button needs="purchase:approve" size="sm" on:click={() => (approving = true)}>{t('Approve')}</Button>{/if}
          {#if bill.status === 'approved'}<Button needs="purchase:pay" size="sm" on:click={() => (paying = true)}>{t('Mark as Paid')}</Button>{/if}
      </div>
    </div>
    {#if bill.warnings.length}
      <Alert variant="warning" title={t('Check before you approve')}><ul class="list-disc space-y-1 pl-4">{#each bill.warnings as warning (warning)}<li>{server(warning)}</li>{/each}</ul></Alert>
    {/if}
    {#if bill.rejectReason}<Alert variant="info" title={label('rejected', 'f')}>{bill.rejectReason}</Alert>{/if}
    <Card>
      <dl class="grid gap-4 text-sm sm:grid-cols-3">
        {#each facts as [label, value] (label)}
          <div><dt class="text-gray-500 dark:text-gray-400">{label}</dt><dd class="break-words font-medium text-gray-900 dark:text-gray-100">{value}</dd></div>
        {/each}
        {#if bill.projectId || $canEdit}
          <div><dt class="text-gray-500 dark:text-gray-400">{t('Project')}</dt><dd class="font-medium text-gray-900 dark:text-gray-100"><ProjectLink projects={bill.projectId ? [{ id: bill.projectId, name: bill.projectName }] : []} editable={$canEdit} save={async (projectId) => { bill = await setBillProject(id, projectId); }} /></dd></div>
        {/if}
      </dl>
    </Card>
    <Card>
      <table use:fitTable class="w-full text-sm text-gray-700 dark:text-gray-300">
        <tbody>
          {#each bill.items ?? [] as item, n (n)}
            <tr class="border-b border-gray-100 dark:border-gray-700"><td class="py-2">{item.description}</td><td class="py-2 text-right">{item.quantity} × {item.unitPrice}</td><td class="py-2 text-right">{money(item.total, bill.currency)}</td></tr>
          {/each}
          <tr><td class="py-2 text-right" colspan="2">{t('Total without VAT')}</td><td class="py-2 text-right">{money(bill.subtotal, bill.currency)}</td></tr>
          {#each bill.vatBreakdown ?? [] as vat, n (n)}
            <tr><td class="py-1 text-right" colspan="2">{t('VAT {0}% on {1}{2}', vat.rate, money(vat.taxable, bill.currency), vat.reason ? ` (${server(vat.reason)})` : '')}</td><td class="py-1 text-right">{money(vat.tax, bill.currency)}</td></tr>
          {/each}
          <tr class="text-lg font-semibold text-gray-900 dark:text-white"><td class="py-2 text-right" colspan="2">{t('Total')}</td><td class="py-2 text-right">{money(bill.total, bill.currency)}</td></tr>
          {#if bill.payable !== bill.total}<tr><td class="py-1 text-right" colspan="2">{t('To pay')}</td><td class="py-1 text-right">{money(bill.payable, bill.currency)}</td></tr>{/if}
        </tbody>
      </table>
    </Card>
    {#if bill.notes}<Card><p class="whitespace-pre-line text-sm text-gray-700 dark:text-gray-300">{bill.notes}</p></Card>{/if}
  {/if}
</div>

<Modal bind:open={approving} title={t('Approve Bill')} size="sm">
  {#if bill && approving}<ApproveForm {bill} oncancel={() => (approving = false)} onsaved={(saved) => { bill = saved; approving = false; toast.success(t('Bill approved')); }} />{/if}
</Modal>

<Modal bind:open={rejecting} title={t('Reject Bill')} size="sm">
  <form class="space-y-4" onsubmit={(event) => { event.preventDefault(); run(() => rejectBill(id, reason), t('Bill rejected')); }}>
    <Input id="rejectReason" label={t('Reason')} bind:value={reason} required helpText={t('Tell the supplier yourself, no message is sent')} />
    <div class="flex justify-end"><Button type="submit" variant="danger" loading={busy}>{t('Reject Bill')}</Button></div>
  </form>
</Modal>

<Modal bind:open={paying} title={t('Mark as Paid')} size="sm">
  <form class="space-y-4" onsubmit={(event) => { event.preventDefault(); run(() => payBill(id, { paidAt, note }), t('Bill marked as paid')); }}>
    <p class="text-sm text-gray-600 dark:text-gray-400">{t('This only records the payment. Make the transfer in your bank.')}</p>
    <Input id="paidAt" label={t('Paid on')} type="date" bind:value={paidAt} required />
    <Input id="paidNote" label={t('Note')} bind:value={note} />
    <div class="flex justify-end"><Button type="submit" loading={busy}>{t('Save Payment')}</Button></div>
  </form>
</Modal>

<ConfirmModal bind:open={deleting} title={t('Delete Bill')} message={t('Delete bill {0}?', bill?.number)} confirmLabel={t('Delete')} on:confirm={remove} on:cancel={() => (deleting = false)} />
