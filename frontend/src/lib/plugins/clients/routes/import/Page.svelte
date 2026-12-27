<script lang="ts">
  import { label, locale, plural, t, value } from '$lib/i18n';
  import { parseCsv } from '$lib/shared/utils/files';
  import { errorMessage } from '$lib/shared/api';
  import { importClients, type ClientStatus } from '$lib/shared/api/clients';
  import { goto } from '$lib/router';
  import { onMount } from 'svelte';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Table from '$lib/shared/components/data/Table.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Progress from '$lib/shared/components/display/Progress.svelte';

  interface ImportRow {
    row: number;
    name: string;
    email: string;
    phone: string;
    status: string;
    creditLimit: number;
    isValid: boolean;
    errors: string[];
  }

  let file: File | null = null;
  let importData: ImportRow[] = [];
  let loading = false;
  let importing = false;
  let error: string | null = null;
  let successMessage: string | null = null;
  let importProgress = 0;
  let importStep = 1;

  const columns = [
    { key: 'row', label: t('Row'), sortable: false },
    { key: 'name', label: t('Name'), sortable: true },
    { key: 'email', label: t('Email'), sortable: true },
    { key: 'phone', label: t('Phone'), sortable: false },
    { key: 'status', label: t('Status'), sortable: true },
    { key: 'creditLimit', label: t('Credit Limit'), sortable: true },
    { key: 'validation', label: t('Validation'), sortable: false }
  ];

  const statusColors: Record<string, 'green' | 'gray' | 'yellow' | 'red'> = {
    active: 'green',
    inactive: 'gray',
    suspended: 'red'
  };

  function handleFileSelect(event: Event) {
    const target = event.target as HTMLInputElement;
    if (target.files && target.files.length > 0) {
      file = target.files[0];
      parseFile();
    }
  }

  function handleDrop(event: DragEvent) {
    event.preventDefault();
    event.stopPropagation();
    
    if (event.dataTransfer?.files && event.dataTransfer.files.length > 0) {
      file = event.dataTransfer.files[0];
      parseFile();
    }
  }

  function handleDragOver(event: DragEvent) {
    event.preventDefault();
    event.stopPropagation();
  }

  async function parseFile() {
    if (!file) return;
    
    loading = true;
    error = null;
    importData = [];
    
    try {
      const text = await file.text();
      const delimiter = file.name.endsWith('.tsv') ? '\t' : ',';
      const lines = parseCsv(text, delimiter);
      
      if (lines.length < 2) {
        throw new Error(t('File must contain at least a header row and one data row'));
      }
      
      const headers = lines[0].map((header) => header.toLowerCase());
      
      const nameIdx = headers.findIndex(h => h === 'name' || h === 'client name');
      const emailIdx = headers.findIndex(h => h === 'email' || h === 'email address');
      const phoneIdx = headers.findIndex(h => h === 'phone' || h === 'phone number');
      const statusIdx = headers.findIndex(h => h === 'status');
      const creditIdx = headers.findIndex(h => h === 'credit limit' || h === 'creditlimit');
      
      if (nameIdx === -1 || emailIdx === -1) {
        throw new Error(t('File must contain "name" and "email" columns'));
      }
      
      for (let i = 1; i < lines.length; i++) {
        const values = lines[i];
        
        if (values.length < Math.max(nameIdx, emailIdx) + 1) {
          continue;
        }
        
        const row: ImportRow = {
          row: i + 1,
          name: values[nameIdx]?.trim() || '',
          email: values[emailIdx]?.trim() || '',
          phone: phoneIdx >= 0 ? values[phoneIdx]?.trim() || '' : '',
          status: statusIdx >= 0 ? values[statusIdx]?.trim().toLowerCase() || 'active' : 'active',
          creditLimit: creditIdx >= 0 ? parseFloat(values[creditIdx]) || 0 : 0,
          isValid: true,
          errors: []
        };
        
        if (!row.name) {
          row.isValid = false;
          row.errors.push(t('Name is required'));
        }
        
        if (!row.email) {
          row.isValid = false;
          row.errors.push(t('Email is required'));
        } else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(row.email)) {
          row.isValid = false;
          row.errors.push(t('Invalid email format'));
        }
        
        if (!['active', 'inactive', 'suspended'].includes(row.status)) {
          row.status = 'active';
        }
        
        importData.push(row);
      }
      
      importStep = 2;
    } catch (err) {
      error = err instanceof Error ? err.message : t('Failed to parse file');
    } finally {
      loading = false;
    }
  }


  async function handleImport() {
    const rows = importData.filter((r) => r.isValid);
    const batchSize = 200;
    let created = 0;
    importing = true;
    importProgress = 0;
    error = null;
    try {
      for (let start = 0; start < rows.length; start += batchSize) {
        const batch = rows.slice(start, start + batchSize);
        const result = await importClients(batch.map(({ name, email, phone, status, creditLimit }) => ({ name, email, phone, status: status as ClientStatus, creditLimit })));
        created += result.created;
        const refused = new Map(result.errors.map((failure) => [batch[failure.row - 1], failure.message]));
        // Rows that were created are removed, so importing again cannot create them twice
        importData = importData.filter((r) => !batch.includes(r) || refused.has(r)).map((r) => (refused.has(r) ? { ...r, isValid: false, errors: [refused.get(r)!] } : r));
        importProgress = Math.round(((start + batch.length) / rows.length) * 100);
      }
      successMessage = plural(created, 'Imported {0} client', 'Imported {0} clients');
      if (importData.length === 0) importStep = 3;
      else error = plural(importData.length, '{0} row was not imported, see below', '{0} rows were not imported, see below');
    } catch (err) {
      error = `${errorMessage(err, t('Failed to import clients'))}${created ? t(' ({0} imported before that)', created) : ''}`;
    } finally {
      importing = false;
    }
  }

  function resetImport() {
    file = null;
    importData = [];
    importStep = 1;
    importProgress = 0;
    error = null;
    successMessage = null;
  }

  function formatCurrency(amount: number): string {
    return new Intl.NumberFormat(locale, { style: 'currency', currency: 'USD' }).format(amount);
  }

  $: validCount = importData.filter(r => r.isValid).length;
  $: invalidCount = importData.filter(r => !r.isValid).length;
</script>

<svelte:head>
  <title>{t('Import Clients')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Import Clients')}</h1>
      <p class="page-description">{t('Import clients from CSV or TSV file')}</p>
    </div>
    <div class="header-actions">
      <Button variant="secondary" on:click={() => goto('/clients')}>
        {t('Back to Clients')}
      </Button>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null}>
      {error}
    </Alert>
  {/if}

  {#if successMessage}
    <Alert variant="success" dismissible on:dismiss={() => successMessage = null}>
      {successMessage}
    </Alert>
  {/if}

  {#if importStep === 1}
    <Card>
      <div 
        class="upload-zone"
        class:dragging={false}
        on:drop={handleDrop}
        on:dragover={handleDragOver}
        on:dragleave={() => {}}
      >
        <input
          type="file"
          id="file-input"
          accept=".csv,.tsv"
          on:change={handleFileSelect}
          class="file-input"
        />
        <label for="file-input" class="upload-label">
          <svg class="upload-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12" />
          </svg>
          <span class="upload-title">{t('Drop your file here or click to browse')}</span>
          <span class="upload-formats">{t('Supported formats: CSV, TSV')}</span>
        </label>
      </div>

      <div class="format-guide">
        <h3>{t('File Format Requirements')}</h3>
        <p>{t('The file must contain the following columns:')}</p>
        <ul>
          <li><strong>name</strong> {t('(required) - Client name')}</li>
          <li><strong>email</strong> {t('(required) - Email address')}</li>
          <li><strong>phone</strong> {t('(optional) - Phone number')}</li>
          <li><strong>status</strong> {t('(optional) - active, inactive, or suspended (default: active)')}</li>
          <li><strong>creditLimit</strong> {t('(optional) - Credit limit amount')}</li>
        </ul>
        <div class="sample-format">
          <h4>{t('Sample CSV:')}</h4>
          <code>name,email,phone,status,creditLimit<br/>Acme Corp,contact@acme.com,+1-555-0100,active,50000</code>
        </div>
      </div>
    </Card>
  {:else if importStep === 2}
    <Card>
      <div class="preview-header">
        <div class="preview-stats">
          <div class="stat-item">
            <span class="stat-label">{t('Total Rows')}</span>
            <span class="stat-value">{importData.length}</span>
          </div>
          <div class="stat-item valid">
            <span class="stat-label">{t('Valid')}</span>
            <span class="stat-value">{validCount}</span>
          </div>
          <div class="stat-item invalid">
            <span class="stat-label">{t('Invalid')}</span>
            <span class="stat-value">{invalidCount}</span>
          </div>
        </div>
        <div class="preview-actions">
          <Button variant="secondary" on:click={resetImport}>
            {t('Cancel')}
          </Button>
          <Button variant="primary" disabled={validCount === 0 || importing} on:click={handleImport}>
            {plural(validCount, 'Import {0} Client', 'Import {0} Clients')}
          </Button>
        </div>
      </div>

      {#if loading}
        <div class="loading-container">
          <Spinner size="lg" />
          <p>{t('Parsing file...')}</p>
        </div>
      {:else}
        <Table {columns}>
          <tbody>
            {#each importData as row}
              <tr class:invalid-row={!row.isValid}>
                <td>{row.row}</td>
                <td class="font-medium">{row.name}</td>
                <td>{row.email}</td>
                <td>{row.phone}</td>
                <td>
                  <Badge variant={statusColors[row.status] || 'gray'} size="sm">
                    {value(row.status)}
                  </Badge>
                </td>
                <td>{formatCurrency(row.creditLimit)}</td>
                <td>
                  {#if row.isValid}
                    <span class="valid-badge">
                      <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7" />
                      </svg>
                      {label('valid')}
                    </span>
                  {:else}
                    <span class="invalid-badge">
                      <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
                      </svg>
                      {row.errors.join(', ')}
                    </span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </Table>
      {/if}
    </Card>
  {:else if importStep === 3}
    <Card>
      <div class="success-container">
        <svg class="success-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z" />
        </svg>
        <h2>{t('Import Complete!')}</h2>
        <p>{successMessage}</p>
        <div class="success-actions">
          <Button variant="secondary" on:click={resetImport}>
            {t('Import More')}
          </Button>
          <Button variant="primary" on:click={() => goto('/clients')}>
            {t('View Clients')}
          </Button>
        </div>
      </div>
    </Card>
  {/if}

  {#if importing}
    <div class="import-progress-overlay">
      <Card>
        <div class="progress-content">
          <Spinner size="lg" />
          <h3>{t('Importing Clients...')}</h3>
          <Progress value={importProgress} showLabel />
          <p>{t('Please do not close this page')}</p>
        </div>
      </Card>
    </div>
  {/if}
</div>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1400px;
    margin: 0 auto;
  }

  .page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 1.5rem;
  }

  .page-title {
    font-size: 1.875rem;
    font-weight: 700;
    color: var(--color-gray-900);
    margin: 0;
  }

  .page-description {
    color: var(--color-gray-500);
    margin-top: 0.25rem;
  }

  .upload-zone {
    border: 2px dashed var(--color-gray-300);
    border-radius: 0.75rem;
    padding: 3rem;
    text-align: center;
    transition: all 0.2s;
    cursor: pointer;
    position: relative;
  }

  .upload-zone:hover,
  .upload-zone.dragging {
    border-color: var(--color-primary-500);
    background-color: var(--color-primary-50);
  }

  .file-input {
    position: absolute;
    width: 100%;
    height: 100%;
    top: 0;
    left: 0;
    opacity: 0;
    cursor: pointer;
  }

  .upload-label {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.75rem;
  }

  .upload-icon {
    width: 3rem;
    height: 3rem;
    color: var(--color-gray-400);
  }

  .upload-title {
    font-size: 1.125rem;
    font-weight: 500;
    color: var(--color-gray-700);
  }

  .upload-formats {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .format-guide {
    margin-top: 2rem;
    padding: 1.5rem;
    background-color: var(--color-gray-50);
    border-radius: 0.5rem;
  }

  .format-guide h3 {
    font-size: 1rem;
    font-weight: 600;
    margin-bottom: 0.75rem;
  }

  .format-guide p {
    font-size: 0.875rem;
    color: var(--color-gray-600);
    margin-bottom: 0.5rem;
  }

  .format-guide ul {
    list-style: disc;
    padding-left: 1.5rem;
    margin-bottom: 1rem;
  }

  .format-guide li {
    font-size: 0.875rem;
    margin-bottom: 0.25rem;
  }

  .sample-format {
    padding: 1rem;
    background-color: white;
    border: 1px solid var(--color-gray-200);
    border-radius: 0.375rem;
  }

  .sample-format h4 {
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--color-gray-500);
    margin-bottom: 0.5rem;
  }

  .sample-format code {
    font-size: 0.75rem;
    font-family: monospace;
    color: var(--color-gray-700);
  }

  .preview-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 1.5rem;
    flex-wrap: wrap;
    gap: 1rem;
  }

  .preview-stats {
    display: flex;
    gap: 1.5rem;
  }

  .stat-item {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .stat-label {
    font-size: 0.75rem;
    color: var(--color-gray-500);
    text-transform: uppercase;
  }

  .stat-value {
    font-size: 1.5rem;
    font-weight: 600;
    color: var(--color-gray-900);
  }

  .stat-item.valid .stat-value {
    color: var(--color-green-600);
  }

  .stat-item.invalid .stat-value {
    color: var(--color-red-600);
  }

  .preview-actions {
    display: flex;
    gap: 0.75rem;
  }

  .loading-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    gap: 1rem;
    color: var(--color-gray-500);
  }

  .invalid-row {
    background-color: var(--color-red-50);
  }

  .valid-badge {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    color: var(--color-green-600);
    font-size: 0.875rem;
  }

  .invalid-badge {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    color: var(--color-red-600);
    font-size: 0.875rem;
  }

  .success-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 4rem 2rem;
    text-align: center;
  }

  .success-icon {
    width: 4rem;
    height: 4rem;
    color: var(--color-green-500);
    margin-bottom: 1rem;
  }

  .success-container h2 {
    font-size: 1.5rem;
    font-weight: 600;
    margin-bottom: 0.5rem;
  }

  .success-container p {
    color: var(--color-gray-500);
    margin-bottom: 1.5rem;
  }

  .success-actions {
    display: flex;
    gap: 0.75rem;
  }

  .import-progress-overlay {
    position: fixed;
    top: 0;
    left: 0;
    right: 0;
    bottom: 0;
    background-color: rgba(0, 0, 0, 0.5);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 1000;
  }

  .progress-content {
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 2rem;
    gap: 1rem;
  }

  .progress-content h3 {
    font-size: 1.125rem;
    font-weight: 600;
    margin: 0;
  }

  .progress-content p {
    font-size: 0.875rem;
    color: var(--color-gray-500);
    margin: 0;
  }
</style>
