<script lang="ts">
  import { plural, t } from '$lib/i18n';
  import { FILE_EXTENSIONS, fileProblem, formatFileSize, MAX_FILE_SIZE, typeOptions } from '$lib/plugins/documents/format';
  import { toast } from '$lib/shared/stores/toast';
  import { uploadDocument, type DocumentType } from '$lib/shared/api/documents';
  import { errorMessage } from '$lib/shared/api';
  import { goto, page } from '$lib/router';
  import Button from '$lib/shared/components/forms/Button.svelte';
  import Input from '$lib/shared/components/forms/Input.svelte';
  import Select from '$lib/shared/components/forms/Select.svelte';
  import Textarea from '$lib/shared/components/forms/Textarea.svelte';
  import Card from '$lib/shared/components/layout/Card.svelte';
  import Spinner from '$lib/shared/components/display/Spinner.svelte';
  import Alert from '$lib/shared/components/display/Alert.svelte';
  import Chip from '$lib/shared/components/display/Chip.svelte';
  import { cn } from '$lib/shared/utils/helpers';

  interface UploadFile {
    file: File;
    id: string;
    name: string;
    size: number;
    type: string;
    status: 'pending' | 'uploading' | 'completed' | 'error';
    error?: string;
    preview?: string;
  }

  const projectId = $page.url.searchParams.get('projectId');
  const back = projectId ? `/time/projects/${projectId}` : '/documents';
  let files: UploadFile[] = [];
  let documentType: string = '';
  let description = '';
  let tags: string[] = [];
  let currentTag = '';
  let dragOver = false;
  let uploading = false;
  let error: string | null = null;

  const types = [{ value: '', label: t('Select document type') }, ...typeOptions];



  function getFileIcon(contentType: string): string {
    if (contentType.startsWith('image/')) return '🖼️';
    if (contentType.includes('pdf')) return '📄';
    if (contentType.includes('word') || contentType.includes('document')) return '📝';
    if (contentType.includes('excel') || contentType.includes('sheet')) return '📊';
    if (contentType.includes('csv') || contentType.includes('text')) return '📃';
    return '📎';
  }

  function createPreview(file: File): Promise<string | undefined> {
    return new Promise((resolve) => {
      if (!file.type.startsWith('image/')) {
        resolve(undefined);
        return;
      }

      const reader = new FileReader();
      reader.onload = (e) => resolve(e.target?.result as string);
      reader.onerror = () => resolve(undefined);
      reader.readAsDataURL(file);
    });
  }

  async function handleFiles(selectedFiles: FileList | null) {
    if (!selectedFiles) return;

    error = null;
    const newFiles: UploadFile[] = [];

    for (const file of Array.from(selectedFiles)) {
      const problem = fileProblem(file);
      
      const uploadFile: UploadFile = {
        file,
        id: crypto.randomUUID(),
        name: file.name,
        size: file.size,
        type: file.type,
        status: problem ? 'error' : 'pending',
        error: problem,
        preview: !problem && file.type.startsWith('image/') ? await createPreview(file) : undefined
      };

      newFiles.push(uploadFile);
    }

    files = [...files, ...newFiles];
  }

  function handleDragOver(event: DragEvent) {
    event.preventDefault();
    dragOver = true;
  }

  function handleDragLeave(event: DragEvent) {
    event.preventDefault();
    dragOver = false;
  }

  function handleDrop(event: DragEvent) {
    event.preventDefault();
    dragOver = false;
    handleFiles(event.dataTransfer?.files ?? null);
  }

  function handleFileInput(event: Event) {
    const target = event.target as HTMLInputElement;
    handleFiles(target.files);
    target.value = ''; // Reset input
  }

  function removeFile(id: string) {
    files = files.filter(f => f.id !== id);
  }

  function addTag() {
    const trimmed = currentTag.trim().toLowerCase();
    if (trimmed && !tags.includes(trimmed)) {
      tags = [...tags, trimmed];
    }
    currentTag = '';
  }

  function removeTag(tag: string) {
    tags = tags.filter(t => t !== tag);
  }

  function handleTagKeydown(event: KeyboardEvent) {
    if (event.key === 'Enter') {
      event.preventDefault();
      addTag();
    } else if (event.key === 'Backspace' && !currentTag && tags.length > 0) {
      tags = tags.slice(0, -1);
    }
  }


  function update(id: string, change: Partial<UploadFile>) {
    files = files.map((f) => (f.id === id ? { ...f, ...change } : f));
  }

  async function handleSubmit() {
    if (!documentType) {
      error = t('Please select a document type');
      return;
    }
    // Files that failed on the server can be sent again; files of a wrong type or size cannot.
    const waiting = files.filter((f) => f.status !== 'completed' && !fileProblem(f.file));
    if (waiting.length === 0) {
      error = files.length ? t('No valid files to upload') : t('Please select at least one file to upload');
      return;
    }
    addTag();
    uploading = true;
    error = null;
    for (const { id, file } of waiting) {
      update(id, { status: 'uploading', error: undefined });
      try {
        await uploadDocument(file, { type: documentType as DocumentType, description: description.trim(), tags, ...(projectId ? { entityType: 'project', entityId: projectId } : {}) });
        update(id, { status: 'completed' });
      } catch (err) {
        update(id, { status: 'error', error: errorMessage(err, t('Upload failed')) });
      }
    }
    uploading = false;
    if (files.every((f) => f.status === 'completed')) {
      toast.success(plural(files.length, 'Document uploaded', '{0} documents uploaded'));
      goto(back);
    } else {
      error = t('Some files were not uploaded. See the reasons below.');
    }
  }

  function handleCancel() {
    goto(back);
  }

  function getStatusIcon(status: string): string {
    switch (status) {
      case 'completed': return '✓';
      case 'error': return '✕';
      case 'uploading': return '↻';
      default: return '○';
    }
  }

</script>

<svelte:head>
  <title>{t('Upload Documents')} | ERP System</title>
</svelte:head>

<div class="page-container">
  <div class="page-header">
    <div class="header-content">
      <h1 class="page-title">{t('Upload Documents')}</h1>
      <p class="page-description">{t('Upload and organize your documents')}</p>
    </div>
  </div>

  {#if error}
    <Alert variant="error" dismissible on:dismiss={() => error = null} class="mb-4">
      {error}
    </Alert>
  {/if}

  <div class="upload-grid">
    <Card class="upload-card">
      <h2 class="section-title">{t('Select Files')}</h2>
      
      <!-- Drag and Drop Zone -->
      <div
        class={cn(
          'drop-zone',
          dragOver && 'drag-over',
          uploading && 'disabled'
        )}
        on:dragover={handleDragOver}
        on:dragleave={handleDragLeave}
        on:drop={handleDrop}
        on:click={() => !uploading && document.getElementById('file-input')?.click()}
        role="button"
        tabindex="0"
      >
        <input
          id="file-input"
          type="file"
          multiple
          accept={FILE_EXTENSIONS.join(',')}
          class="hidden"
          on:change={handleFileInput}
          disabled={uploading}
        />
        
        <svg class="upload-icon" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12" />
        </svg>
        
        <p class="upload-text">
          <span class="font-medium">{t('Click to upload')}</span> {t('or drag and drop')}
        </p>
        <p class="upload-hint">
          {t('PDF, Word, Excel, PowerPoint, text and images up to {0}', formatFileSize(MAX_FILE_SIZE))}
        </p>
      </div>

      <!-- File List -->
      {#if files.length > 0}
        <div class="file-list">
          <h3 class="file-list-title">{t('Selected Files ({0})', files.length)}</h3>
          
          {#each files as file (file.id)}
            <div class="file-item" class:has-error={file.status === 'error'}>
              <div class="file-preview">
                {#if file.preview}
                  <img src={file.preview} alt={file.name} class="preview-image" />
                {:else}
                  <span class="file-icon">{getFileIcon(file.type)}</span>
                {/if}
              </div>
              
              <div class="file-info">
                <div class="file-name" title={file.name}>{file.name}</div>
                <div class="file-meta">
                  <span>{formatFileSize(file.size)}</span>
                  {#if file.status === 'error'}
                    <span class="error-text">{file.error}</span>
                  {/if}
                </div>
                
              </div>
              
              <div class="file-status">
                {#if file.status === 'completed'}
                  <span class="status-icon success">{getStatusIcon(file.status)}</span>
                {:else if file.status === 'error'}
                  <span class="status-icon error">{getStatusIcon(file.status)}</span>
                {:else if file.status === 'uploading'}
                  <Spinner size="sm" />
                {/if}
                
                {#if !uploading}
                  <button
                    type="button"
                    class="remove-btn"
                    on:click={() => removeFile(file.id)}
                    title={t('Remove file')}
                  >
                    <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                      <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
                    </svg>
                  </button>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </Card>

    <Card class="metadata-card">
      <h2 class="section-title">{t('Document Details')}</h2>
      
      <form on:submit|preventDefault={handleSubmit} class="metadata-form">
        <div class="form-group">
          <Select
            id="document-type"
            label={t('Document Type')}
            options={types}
            bind:value={documentType}
            required
            disabled={uploading}
          />
        </div>

        <div class="form-group">
          <Textarea
            id="description"
            label={t('Description')}
            bind:value={description}
            placeholder={t('Add a description for these documents...')}
            rows={4}
            maxLength={500}
            disabled={uploading}
          />
        </div>

        <div class="form-group">
          <label class="tags-label" for="tags-input">
            {t('Tags')}
            <span class="help-text">{t('Press Enter to add tags')}</span>
          </label>
          
          <div class="tags-input-container">
            {#each tags as tag}
              <Chip variant="primary" size="sm" removable on:click={() => removeTag(tag)}>
                {tag}
              </Chip>
            {/each}
            
            <input
              id="tags-input"
              type="text"
              class="tags-input"
              placeholder={tags.length === 0 ? t('Add tags...') : ''}
              bind:value={currentTag}
              on:keydown={handleTagKeydown}
              on:blur={addTag}
              disabled={uploading}
            />
          </div>
        </div>

        <div class="form-actions">
          <Button variant="secondary" on:click={handleCancel} disabled={uploading}>
            {t('Cancel')}
          </Button>
          <Button 
            variant="primary" 
            type="submit" 
            loading={uploading}
            disabled={files.length === 0 || !documentType}
          >
            {uploading ? t('Uploading...') : t('Upload {0}', files.length > 0 ? `(${files.filter(f => f.status === 'pending').length})` : '')}
          </Button>
        </div>
      </form>
    </Card>
  </div>
</div>

<style>
  .page-container {
    padding: 1.5rem;
    max-width: 1200px;
    margin: 0 auto;
  }

  .page-header {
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

  .upload-grid {
    display: grid;
    grid-template-columns: 1.5fr 1fr;
    gap: 1.5rem;
  }

  :global(.upload-card),
  :global(.metadata-card) {
    padding: 1.5rem;
  }

  .section-title {
    font-size: 1.125rem;
    font-weight: 600;
    color: var(--color-gray-900);
    margin: 0 0 1.25rem 0;
    padding-bottom: 0.75rem;
    border-bottom: 1px solid var(--color-gray-200);
  }

  .drop-zone {
    border: 2px dashed var(--color-gray-300);
    border-radius: 0.75rem;
    padding: 2.5rem;
    text-align: center;
    cursor: pointer;
    transition: all 0.2s ease;
    background-color: var(--color-gray-50);
  }

  .drop-zone:hover:not(.disabled) {
    border-color: var(--color-primary-400);
    background-color: var(--color-primary-50);
  }

  .drop-zone.drag-over {
    border-color: var(--color-primary-500);
    background-color: var(--color-primary-100);
  }

  .drop-zone.disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .upload-icon {
    width: 3rem;
    height: 3rem;
    color: var(--color-gray-400);
    margin: 0 auto 1rem;
  }

  .upload-text {
    color: var(--color-gray-600);
    margin-bottom: 0.5rem;
  }

  .upload-hint {
    font-size: 0.875rem;
    color: var(--color-gray-400);
  }

  .file-list {
    margin-top: 1.5rem;
  }

  .file-list-title {
    font-size: 0.875rem;
    font-weight: 600;
    color: var(--color-gray-700);
    margin-bottom: 0.75rem;
  }

  .file-item {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.75rem;
    background-color: var(--color-gray-50);
    border-radius: 0.5rem;
    margin-bottom: 0.5rem;
    border: 1px solid transparent;
  }

  .file-item.has-error {
    border-color: var(--color-red-300);
    background-color: var(--color-red-50);
  }

  .file-preview {
    width: 3rem;
    height: 3rem;
    flex-shrink: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    background-color: white;
    border-radius: 0.375rem;
    overflow: hidden;
  }

  .preview-image {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .file-icon {
    font-size: 1.25rem;
  }

  .file-info {
    flex: 1;
    min-width: 0;
  }

  .file-name {
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-900);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .file-meta {
    font-size: 0.75rem;
    color: var(--color-gray-500);
    display: flex;
    gap: 0.5rem;
    margin-top: 0.125rem;
  }

  .error-text {
    color: var(--color-red-600);
  }

  .file-progress {
    margin-top: 0.5rem;
  }

  .file-status {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .status-icon {
    width: 1.5rem;
    height: 1.5rem;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: 50%;
    font-size: 0.75rem;
    font-weight: 600;
  }

  .status-icon.success {
    background-color: var(--color-green-100);
    color: var(--color-green-600);
  }

  .status-icon.error {
    background-color: var(--color-red-100);
    color: var(--color-red-600);
  }

  .remove-btn {
    padding: 0.25rem;
    color: var(--color-gray-400);
    background: none;
    border: none;
    cursor: pointer;
    border-radius: 0.25rem;
    transition: all 0.15s ease;
  }

  .remove-btn:hover {
    color: var(--color-red-500);
    background-color: var(--color-red-50);
  }

  .metadata-form {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
  }

  .form-group {
    display: flex;
    flex-direction: column;
  }

  .tags-label {
    display: block;
    font-size: 0.875rem;
    font-weight: 500;
    color: var(--color-gray-700);
    margin-bottom: 0.5rem;
  }

  .help-text {
    font-weight: 400;
    color: var(--color-gray-400);
    margin-left: 0.5rem;
    font-size: 0.75rem;
  }

  .tags-input-container {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    padding: 0.5rem;
    border: 1px solid var(--color-gray-300);
    border-radius: 0.5rem;
    background-color: white;
    min-height: 2.75rem;
  }

  .tags-input-container:focus-within {
    border-color: var(--color-primary-500);
    box-shadow: 0 0 0 2px var(--color-primary-100);
  }

  .tags-input {
    flex: 1;
    min-width: 80px;
    border: none;
    background: none;
    font-size: 0.875rem;
    color: var(--color-gray-900);
    outline: none;
  }

  .tags-input::placeholder {
    color: var(--color-gray-400);
  }

  .form-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.75rem;
    padding-top: 1rem;
    border-top: 1px solid var(--color-gray-200);
    margin-top: auto;
  }

  @media (max-width: 968px) {
    .upload-grid {
      grid-template-columns: 1fr;
    }
  }
</style>
