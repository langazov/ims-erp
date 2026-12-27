<script lang="ts">
  import Link from '$lib/shared/components/display/Link.svelte';
  import { locale, server, t, value } from '$lib/i18n';
  import { formatFileSize, statusVariant, typeIcon, typeLabel } from '$lib/plugins/documents/format';
  import { describe } from '$lib/shared/utils/activity';
  import { toast } from '$lib/shared/stores/toast';
  import { deleteDocument, downloadDocument, getDocumentById, reprocessDocument, updateDocument, type Document } from '$lib/shared/api/documents';
  import { getActivity, type Activity } from '$lib/shared/api/activity';
  import { errorMessage } from '$lib/shared/api';
  import { can } from '$lib/shared/stores/permissions';
  import { onDestroy, onMount } from 'svelte';
  import { page } from '$lib/router';
  import { goto } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Badge from '$lib/shared/components/display/Badge.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Modal from '$lib/shared/components/layout/Modal.svelte';
  import Tabs from '$lib/shared/components/layout/Tabs.svelte';
  import Chip from '$lib/shared/components/display/Chip.svelte';
  import { cn } from '$lib/shared/utils/helpers';

  const documentId = $page.params.id;

  let document: Document | null = null;
  let loading = true;
  let error: string | null = null;
  let activeTab = 'preview';
  let showDeleteModal = false;
  let deleting = false;
  let activity: Activity[] = [];
  let timer: ReturnType<typeof setTimeout>;
  let stopped = false;
  // Every load brings a new link. Keep the first, or the preview would start again.
  let previewUrl = '';
  $: if (document && !previewUrl) previewUrl = document.url;
  let isEditingTags = false;
  let newTag = '';
  let isEditingDescription = false;
  let editedDescription = '';

  const tabs = [
    { id: 'preview', label: t('Preview') },
    { id: 'details', label: t('Details') },
    { id: 'activity', label: t('Activity') }
  ];


  function formatDate(date: string): string {
    return new Date(date).toLocaleDateString(locale, {
      month: 'short',
      day: 'numeric',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit'
    });
  }


  function canPreview(contentType: string): boolean {
    return contentType.startsWith('image/') || contentType === 'application/pdf';
  }

  async function loadDocument() {
    try {
      const loaded = await getDocumentById(documentId);
      if (stopped) return;
      document = loaded;
      if (!isEditingDescription) editedDescription = loaded.description || '';
      if ($can('analytics:read')) activity = (await getActivity({ entityId: documentId, pageSize: 50 })).data;
    } catch (err) {
      error = errorMessage(err, t('Failed to load document'));
    } finally {
      loading = false;
    }
    // Text and previews are made in the background.
    if (!stopped && document?.status === 'processing' && !error) timer = setTimeout(loadDocument, 3000);
  }

  async function reprocess() {
    try {
      document = await reprocessDocument(documentId);
      clearTimeout(timer);
      timer = setTimeout(loadDocument, 1500);
    } catch (err) {
      toast.error(errorMessage(err, t('Failed to read the document again')));
    }
  }

  /** Saves a change and shows what the server made of it. */
  async function save(change: { tags?: string[]; description?: string }): Promise<boolean> {
    try {
      document = await updateDocument(documentId, change);
      return true;
    } catch (err) {
      toast.error(errorMessage(err, t('Failed to save the change')));
      return false;
    }
  }

  async function handleDownload() {
    try {
      await downloadDocument(documentId);
    } catch (err) {
      toast.error(errorMessage(err, t('Failed to download the document')));
    }
  }


  function handleDelete() {
    showDeleteModal = true;
  }

  async function confirmDelete() {
    deleting = true;
    try {
      await deleteDocument(documentId);
      toast.success(t('Document deleted'));
      goto('/documents');
    } catch (err) {
      toast.error(errorMessage(err, t('Failed to delete document')));
      showDeleteModal = false;
    } finally {
      deleting = false;
    }
  }


  async function addTag() {
    const tag = newTag.trim().toLowerCase();
    newTag = '';
    if (tag && document && !document.tags.includes(tag)) await save({ tags: [...document.tags, tag] });
  }

  async function removeTag(tag: string) {
    if (document && isEditingTags) await save({ tags: document.tags.filter((t) => t !== tag) });
  }

  function handleTagKeydown(event: KeyboardEvent) {
    if (event.key === 'Enter') {
      event.preventDefault();
      addTag();
    }
  }

  async function saveDescription() {
    if (await save({ description: editedDescription.trim() })) isEditingDescription = false;
  }

  function cancelEditDescription() {
    editedDescription = document?.description || '';
    isEditingDescription = false;
  }


  onMount(loadDocument);
  onDestroy(() => {
    stopped = true;
    clearTimeout(timer);
  });
</script>

<svelte:head>
  <title>{document ? document.name : t('Document Details')} | ERP System</title>
</svelte:head>

<div class="page-container">
  {#if loading}
    <div class="loading-container">
      <Spinner size="lg" />
      <p>{t('Loading document details...')}</p>
    </div>
  {:else if error}
    <div class="error-container">
      <Alert variant="error">{error}</Alert>
      <Button variant="secondary" on:click={() => goto('/documents')}>
        {t('Back to Documents')}
      </Button>
    </div>
  {:else if document}
    <div class="page-header">
      <div class="header-content">
        <div class="header-title">
          <span class="document-icon">{typeIcon(document.type)}</span>
          <div class="header-text">
            <h1 class="page-title" title={document.name}>{document.name}</h1>
            <div class="header-meta">
              <Badge variant={statusVariant(document.status)} size="sm">
                {value(document.status)}
              </Badge>
              <span class="meta-item">{typeLabel(document.type)}</span>
              <span class="meta-item">{formatFileSize(document.size)}</span>
            </div>
          </div>
        </div>
      </div>
      <div class="header-actions">
        <Button variant="secondary" on:click={handleDownload}>
          <svg class="w-4 h-4 mr-2" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4" />
          </svg>
          {t('Download')}
        </Button>
        <Button needs="document:delete" variant="danger" on:click={handleDelete}>
          <svg class="w-4 h-4 mr-2" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
          </svg>
          {t('Delete')}
        </Button>
      </div>
    </div>

    <Tabs {tabs} bind:activeTab>
      {#if activeTab === 'preview'}
        <div class="preview-section">
          {#if canPreview(document.mimeType)}
            <Card class="preview-card">
              {#if document.mimeType === 'application/pdf'}
                <iframe class="w-full rounded border-0" style="height: 70vh" src={previewUrl} title={document.name}></iframe>
              {:else}
                <img class="mx-auto max-w-full" style="max-height: 70vh" src={previewUrl} alt={document.name} />
              {/if}
            </Card>
          {:else}
            <Card class="preview-card">
              <div class="preview-placeholder no-preview">
                <svg class="preview-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" />
                </svg>
                <p class="preview-text">{t('Preview not available')}</p>
                <p class="preview-hint">{t('This file type cannot be previewed. Download to view.')}</p>
                <Button variant="secondary" size="sm" on:click={handleDownload}>
                  {t('Download Document')}
                </Button>
              </div>
            </Card>
          {/if}

          <!-- Quick Info -->
          <div class="quick-info-grid">
            <Card class="info-card">
              <h3 class="info-title">{t('Document Info')}</h3>
              <dl class="info-list">
                <div class="info-item">
                  <dt>{t('Type')}</dt>
                  <dd>{typeLabel(document.type)}</dd>
                </div>
                <div class="info-item">
                  <dt>{t('Size')}</dt>
                  <dd>{formatFileSize(document.size)}</dd>
                </div>
                <div class="info-item">
                  <dt>{t('Text confidence')}</dt>
                  <dd>
                    {#if document.ocrConfidence}
                      <span class={cn(
                        'confidence-badge',
                        document.ocrConfidence >= 0.9 ? 'high' :
                        document.ocrConfidence >= 0.7 ? 'medium' : 'low'
                      )}>
                        {Math.round(document.ocrConfidence * 100)}%
                      </span>
                    {:else}
                      N/A
                    {/if}
                  </dd>
                </div>
              </dl>
            </Card>

            <Card class="info-card">
              <h3 class="info-title">{t('Upload Info')}</h3>
              <dl class="info-list">
                <div class="info-item">
                  <dt>{t('Uploaded By')}</dt>
                  <dd>{document.uploadedBy}</dd>
                </div>
                <div class="info-item">
                  <dt>{t('Upload Date')}</dt>
                  <dd>{formatDate(document.createdAt)}</dd>
                </div>
                {#if document.entityType === 'project' && document.entityId}
                  <div class="info-item">
                    <dt>{t('Project')}</dt>
                    <dd><Link class="text-primary-600 hover:underline" href="/time/projects/{document.entityId}">{t('Open project')}</Link></dd>
                  </div>
                {/if}
                <div class="info-item">
                  <dt>{t('Document ID')}</dt>
                  <dd class="mono">{document.id}</dd>
                </div>
                <div class="info-item">
                  <dt>{t('Content Type')}</dt>
                  <dd class="mono">{document.mimeType}</dd>
                </div>
              </dl>
            </Card>
          </div>
        </div>
      {:else if activeTab === 'details'}
        <div class="details-section">
          <Card>
            <div class="details-header">
              <h3 class="section-title">{t('Description')}</h3>
              {#if !isEditingDescription}
                <Button needs="document:write" variant="ghost" size="sm" on:click={() => isEditingDescription = true}>
                  {t('Edit')}
                </Button>
              {/if}
            </div>
            
            {#if isEditingDescription}
              <div class="description-edit">
                <Textarea
                  id="description"
                  bind:value={editedDescription}
                  rows={4}
                  placeholder={t('Add a description...')}
                />
                <div class="edit-actions">
                  <Button variant="secondary" size="sm" on:click={cancelEditDescription}>
                    {t('Cancel')}
                  </Button>
                  <Button variant="primary" size="sm" on:click={saveDescription}>
                    {t('Save')}
                  </Button>
                </div>
              </div>
            {:else}
              <p class="description-text">
                {document.description || t('No description provided.')}
              </p>
            {/if}
          </Card>

          <Card class="tags-card">
            <div class="tags-header">
              <h3 class="section-title">{t('Tags')}</h3>
              <Button needs="document:write"
                variant="ghost" 
                size="sm" 
                on:click={() => isEditingTags = !isEditingTags}
              >
                {isEditingTags ? t('Done') : t('Edit')}
              </Button>
            </div>
            
            <div class="tags-container">
              {#each document.tags as tag}
                <Chip 
                  variant="primary" 
                  size="md" 
                  removable={isEditingTags}
                  on:click={() => removeTag(tag)}
                >
                  {tag}
                </Chip>
              {/each}
              
              {#if isEditingTags}
                <input
                  type="text"
                  class="tag-input"
                  placeholder={t('Add tag...')}
                  bind:value={newTag}
                  on:keydown={handleTagKeydown}
                  on:blur={addTag}
                />
              {/if}
            </div>
          </Card>

          <Card class="extracted-text-card">
            <div class="details-header">
              <h3 class="section-title">{t('Recognised Text')}</h3>
              <Button needs="document:write" variant="ghost" size="sm" on:click={reprocess} disabled={document.status === 'processing'}>
                {document.status === 'processing' ? t('Reading…') : t('Read Again')}
              </Button>
            </div>
            {#if document.ocrText}
              <div class="extracted-text">
                <pre>{document.ocrText}</pre>
              </div>
            {:else}
              <p class="description-text">
                {server(document.processingNote ?? '') || (document.status === 'processing' ? t('The text is being read.') : t('No text was found.'))}
              </p>
            {/if}
          </Card>
        </div>
      {:else if activeTab === 'activity'}
        <div class="activity-section">
          <Card>
            <h3 class="section-title">{t('Activity Log')}</h3>
            <div class="activity-list">
              {#each activity as entry (entry.id)}
                <div class="activity-item">
                  <div class="activity-content">
                    <p class="activity-text">{describe(entry)}</p>
                    <p class="activity-meta">{entry.userEmail || t('System')} • {formatDate(entry.createdAt)}</p>
                  </div>
                </div>
              {:else}
                <p class="activity-meta">{t('Nothing recorded yet')}</p>
              {/each}
            </div>
          </Card>
        </div>
      {/if}
    </Tabs>
  {:else}
    <Alert variant="error">{t('Document not found')}</Alert>
  {/if}
</div>

<!-- Delete Modal -->
<Modal
  bind:open={showDeleteModal}
  title={t('Delete Document')}
  size="sm"
>
  <p>{t('Are you sure you want to delete')} <strong>{document?.name}</strong>?</p>
  <p class="delete-warning">{t('This action cannot be undone. The document will be permanently deleted.')}</p>
  
  <svelte:fragment slot="footer" let:close>
    <Button variant="secondary" on:click={() => { close(); showDeleteModal = false; }} disabled={deleting}>
      {t('Cancel')}
    </Button>
    <Button variant="danger" on:click={confirmDelete} loading={deleting}>
      {deleting ? t('Deleting...') : t('Delete')}
    </Button>
  </svelte:fragment>
</Modal>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1200px;
    margin: 0 auto;
  }

  .loading-container,
  .error-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 3rem;
    gap: 1rem;
    color: var(--color-gray-500);
  }

  .page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 1.5rem;
    gap: 1rem;
  }

  .header-content {
    flex: 1;
    min-width: 0;
  }

  .header-title {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }

  .document-icon {
    font-size: 2rem;
    flex-shrink: 0;
  }

  .header-text {
    min-width: 0;
  }

  .page-title {
    font-size: 1.5rem;
    font-weight: 700;
    color: var(--color-gray-900);
    margin: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .header-meta {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    margin-top: 0.25rem;
    flex-wrap: wrap;
  }

  .meta-item {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .header-actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }

  .preview-section {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  :global(.preview-card) {
    padding: 0;
    overflow: hidden;
  }

  .preview-placeholder {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 4rem;
    gap: 1rem;
    background: linear-gradient(135deg, var(--color-gray-50) 0%, var(--color-gray-100) 100%);
  }

  .preview-placeholder.no-preview {
    background: var(--color-yellow-50);
  }

  .preview-icon {
    width: 4rem;
    height: 4rem;
    color: var(--color-gray-400);
  }

  .preview-placeholder.no-preview .preview-icon {
    color: var(--color-yellow-500);
  }

  .preview-text {
    font-size: 1.125rem;
    font-weight: 600;
    color: var(--color-gray-700);
    margin: 0;
  }

  .preview-hint {
    font-size: 0.875rem;
    color: var(--color-gray-500);
    margin: 0;
  }

  .quick-info-grid {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 1rem;
  }

  :global(.info-card) {
    padding: 1.25rem;
  }

  .info-title {
    font-size: 0.875rem;
    font-weight: 600;
    color: var(--color-gray-700);
    margin: 0 0 1rem 0;
    text-transform: uppercase;
    letter-spacing: 0.025em;
  }

  .info-list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .info-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .info-item dt {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .info-item dd {
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-900);
    margin: 0;
  }

  .info-item dd.mono {
    font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
    font-size: 0.75rem;
    color: var(--color-gray-600);
  }

  .confidence-badge {
    padding: 0.125rem 0.5rem;
    border-radius: 9999px;
    font-size: 0.75rem;
    font-weight: 600;
  }

  .confidence-badge.high {
    background-color: var(--color-green-100);
    color: var(--color-green-700);
  }

  .confidence-badge.medium {
    background-color: var(--color-yellow-100);
    color: var(--color-yellow-700);
  }

  .confidence-badge.low {
    background-color: var(--color-red-100);
    color: var(--color-red-700);
  }

  .details-section {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  :global(.tags-card),
  :global(.extracted-text-card) {
    padding: 1.25rem;
  }

  .details-header,
  .tags-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 1rem;
  }

  .section-title {
    font-size: 1rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin: 0;
  }

  .description-text {
    color: var(--color-gray-600);
    line-height: 1.6;
    margin: 0;
  }

  .description-edit {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .edit-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.5rem;
  }

  .tags-container {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }

  .tag-input {
    padding: 0.375rem 0.75rem;
    border: 1px solid var(--color-gray-300);
    border-radius: 9999px;
    font-size: 0.875rem;
    outline: none;
    min-width: 100px;
  }

  .tag-input:focus {
    border-color: var(--color-primary-500);
    box-shadow: 0 0 0 2px var(--color-primary-100);
  }

  .extracted-text {
    background-color: var(--color-gray-50);
    border-radius: 0.5rem;
    padding: 1rem;
    max-height: 300px;
    overflow-y: auto;
  }

  .extracted-text pre {
    margin: 0;
    font-size: 0.875rem;
    color: var(--color-gray-700);
    white-space: pre-wrap;
    word-wrap: break-word;
  }

  .versions-section,
  .activity-section {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .versions-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 1rem;
  }

  .versions-list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .version-item {
    display: flex;
    align-items: flex-start;
    gap: 1rem;
    padding: 1rem;
    background-color: var(--color-gray-50);
    border-radius: 0.5rem;
    border: 1px solid transparent;
  }

  .version-item.is-current {
    border-color: var(--color-primary-200);
    background-color: var(--color-primary-50);
  }

  .version-icon {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.25rem;
  }

  .version-number {
    width: 2.5rem;
    height: 2.5rem;
    display: flex;
    align-items: center;
    justify-content: center;
    background-color: var(--color-primary-600);
    color: white;
    border-radius: 50%;
    font-size: 0.75rem;
    font-weight: 600;
  }

  .current-badge {
    font-size: 0.625rem;
    font-weight: 600;
    color: var(--color-primary-600);
    text-transform: uppercase;
  }

  .version-info {
    flex: 1;
  }

  .version-meta {
    display: flex;
    gap: 0.5rem;
    align-items: center;
  }

  .version-uploader {
    font-weight: 500;
    color: var(--color-gray-900);
  }

  .version-date {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .version-size {
    font-size: 0.875rem;
    color: var(--color-gray-600);
    margin-top: 0.25rem;
  }

  .version-notes {
    font-size: 0.875rem;
    color: var(--color-gray-600);
    margin: 0.5rem 0 0 0;
    font-style: italic;
  }

  .version-actions {
    display: flex;
    gap: 0.5rem;
  }

  .activity-list {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .activity-item {
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
  }

  .activity-icon {
    width: 2rem;
    height: 2rem;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: 50%;
    flex-shrink: 0;
  }

  .activity-icon.success {
    background-color: var(--color-green-100);
    color: var(--color-green-600);
  }

  .activity-icon.info {
    background-color: var(--color-blue-100);
    color: var(--color-blue-600);
  }

  .activity-content {
    flex: 1;
    padding-top: 0.25rem;
  }

  .activity-text {
    font-weight: 500;
    color: var(--color-gray-900);
    margin: 0;
  }

  .activity-meta {
    font-size: 0.875rem;
    color: var(--color-gray-500);
    margin: 0.125rem 0 0 0;
  }

  .share-form {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
  }

  .share-permissions {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .permission-label {
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-700);
  }

  .permission-options {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .permission-option {
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
    padding: 0.75rem;
    border: 1px solid var(--color-gray-200);
    border-radius: 0.5rem;
    cursor: pointer;
    transition: all 0.15s ease;
  }

  .permission-option:hover {
    border-color: var(--color-gray-300);
  }

  .permission-option.selected {
    border-color: var(--color-primary-500);
    background-color: var(--color-primary-50);
  }

  .permission-option input {
    margin-top: 0.125rem;
  }

  .permission-content {
    display: flex;
    flex-direction: column;
  }

  .permission-title {
    font-weight: 500;
    color: var(--color-gray-900);
  }

  .permission-desc {
    font-size: 0.875rem;
    color: var(--color-gray-500);
  }

  .delete-warning {
    font-size: 0.875rem;
    color: var(--color-gray-600);
    margin-top: 0.5rem;
  }

  @media (max-width: 768px) {
    .page-header {
      flex-direction: column;
    }

    .header-actions {
      width: 100%;
      justify-content: flex-start;
    }

    .quick-info-grid {
      grid-template-columns: 1fr;
    }

    .version-item {
      flex-direction: column;
      gap: 0.75rem;
    }

    .version-actions {
      width: 100%;
      justify-content: flex-start;
    }
  }
</style>
