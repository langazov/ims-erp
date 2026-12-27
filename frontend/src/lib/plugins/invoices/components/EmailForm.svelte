<script lang="ts">
  import { t } from '$lib/i18n';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import { errorMessage } from '$lib/shared/api';
  import { emailInvoice, type Invoice } from '$lib/shared/api/invoices';

  let { invoice, onsent }: { invoice: Invoice; onsent: (to: string) => void } = $props();
  let to = $state('');
  let message = $state('');
  let error = $state('');
  let sending = $state(false);

  $effect(() => {
    to = invoice.buyer?.email ?? '';
  });

  async function send(event: Event) {
    event.preventDefault();
    error = '';
    sending = true;
    try {
      await emailInvoice(invoice.id, { to: to.trim(), message: message.trim() });
      onsent(to.trim());
    } catch (err) {
      error = errorMessage(err, t('The email could not be sent'));
    } finally {
      sending = false;
    }
  }
</script>

<form class="space-y-4" onsubmit={send}>
  {#if error}<Alert variant="error">{error}</Alert>{/if}
  <Input id="emailTo" label={t('To##address')} type="email" bind:value={to} required />
  <Textarea id="emailMessage" label={t('Message (optional)')} bind:value={message} rows={4} />
  <p class="text-sm text-gray-500 dark:text-gray-400">
    {invoice.payUrl ? t('The PDF is attached, and the email has the link for online payment.') : t('The PDF is attached.')}
  </p>
  <Button type="submit" loading={sending}>{t('Send')}</Button>
</form>
