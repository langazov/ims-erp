import { t } from '$lib/i18n';
import type { Document, DocumentStatus, DocumentType } from '$lib/shared/api/documents';
import type { Option } from '$lib/shared/utils/options';

const types: Record<DocumentType, { label: string; icon: string }> = {
  invoice: { label: t('Invoice'), icon: 'invoices' },
  contract: { label: t('Contract'), icon: 'text' },
  receipt: { label: t('Receipt##document'), icon: 'invoices' },
  report: { label: t('Report'), icon: 'chart' },
  image: { label: t('Image'), icon: 'image' },
  other: { label: t('Other'), icon: 'file' }
};

export const typeOptions: Option[] = Object.entries(types).map(([value, { label }]) => ({ value, label }));

export const statusOptions: Option[] = [
  { value: 'processing', label: t('Processing') },
  { value: 'processed', label: t('Processed') },
  { value: 'failed', label: t('Failed') }
];

export function typeLabel(type: string): string {
  return types[type as DocumentType]?.label ?? type;
}

export function typeIcon(type: string): string {
  return types[type as DocumentType]?.icon ?? 'file';
}

export function statusVariant(status: DocumentStatus): 'green' | 'yellow' | 'red' | 'blue' {
  return ({ processed: 'green', processing: 'blue', failed: 'red', uploaded: 'yellow' } as const)[status] ?? 'yellow';
}

export function formatFileSize(bytes: number): string {
  if (bytes <= 0) return '0 Bytes';
  const units = [t('Bytes'), 'KB', 'MB', 'GB'];
  const unit = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  return `${parseFloat((bytes / 1024 ** unit).toFixed(2))} ${units[unit]}`;
}

/** The largest upload that the server accepts. */
export const MAX_FILE_SIZE = 25 * 1024 * 1024;

export const FILE_EXTENSIONS = ['.pdf', '.docx', '.xlsx', '.pptx', '.jpg', '.jpeg', '.png', '.gif', '.txt', '.csv', '.zip'];

/** Says why a file cannot be uploaded, or returns an empty string. */
export function fileProblem(file: { name: string; size: number }): string {
  if (file.size === 0) return t('The file is empty');
  if (file.size > MAX_FILE_SIZE) return t('File is larger than {0}', formatFileSize(MAX_FILE_SIZE));
  const dot = file.name.lastIndexOf('.');
  if (dot < 0 || !FILE_EXTENSIONS.includes(file.name.slice(dot).toLowerCase())) return t('File type not supported. Allowed: {0}', FILE_EXTENSIONS.join(', '));
  return '';
}

/** Splits text around the matches of a search, so that they can be marked without building HTML. */
export function matches(text: string, query: string): { text: string; match: boolean }[] {
  const wanted = query.trim();
  if (!wanted) return [{ text, match: false }];
  const pattern = new RegExp(`(${wanted.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')})`, 'gi');
  return text
    .split(pattern)
    .map((part, i) => ({ text: part, match: i % 2 === 1 }))
    .filter((part) => part.text);
}

/** The part of a document's text around the first match, or an empty string. */
export function excerpt(document: Pick<Document, 'ocrText'>, query: string): string {
  const text = document.ocrText ?? '';
  const at = query.trim() ? text.toLowerCase().indexOf(query.trim().toLowerCase()) : -1;
  if (at < 0) return '';
  const start = Math.max(0, at - 40);
  return `${start ? '…' : ''}${text.slice(start, at + 80)}${text.length > at + 80 ? '…' : ''}`;
}
