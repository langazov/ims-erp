// Documents API
import api from './index';

export type DocumentType = 'invoice' | 'contract' | 'receipt' | 'report' | 'image' | 'other';
export type DocumentStatus = 'uploaded' | 'processing' | 'processed' | 'failed';

export interface Document {
  id: string;
  tenantId: string;
  name: string;
  originalName: string;
  type: DocumentType;
  status: DocumentStatus;
  mimeType: string;
  size: number;
  url: string;
  thumbnailUrl: string | null;
  ocrText: string | null;
  entityType: string | null;
  entityId: string | null;
  tags: string[];
  uploadedBy: string;
  description: string;
  ocrConfidence: number;
  /** Why text or a preview is missing */
  processingNote: string;
  createdAt: string;
  updatedAt: string;
}

export interface DocumentFilter {
  type?: DocumentType;
  status?: DocumentStatus;
  entityType?: string;
  entityId?: string;
  search?: string;
  tags?: string;
  hasText?: boolean;
  uploadedBy?: string;
  dateFrom?: string;
  dateTo?: string;
  page?: number;
  pageSize?: number;
  sortBy?: string;
  sortOrder?: 'asc' | 'desc';
}

export interface DocumentListResponse {
  data: Document[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

export interface UploadDocumentRequest {
  name?: string;
  type?: DocumentType;
  entityType?: string;
  entityId?: string;
  tags?: string[];
  description?: string;
}

const BASE_PATH = '/documents';

export async function getDocuments(filter?: DocumentFilter): Promise<DocumentListResponse> {
  const params = filter as Record<string, string | number | boolean | undefined>;
  return withPageLinks(api.get(`${BASE_PATH}`, params));
}

export async function getDocumentById(id: string): Promise<Document> {
  return withLinks(await api.get(`${BASE_PATH}/${id}`));
}

export async function uploadDocument(file: File, metadata?: UploadDocumentRequest): Promise<Document> {
  const formData = new FormData();
  formData.append('file', file);
  if (metadata) {
    Object.entries(metadata).forEach(([key, value]) => {
      if (value !== undefined) {
        formData.append(key, Array.isArray(value) ? value.join(',') : String(value));
      }
    });
  }
  return withLinks(await api.post<Document>(BASE_PATH, formData));
}

/** The server sends paths; pages need full addresses. */
function withLinks(document: Document): Document {
  return {
    ...document,
    url: api.resolve(document.url),
    thumbnailUrl: document.thumbnailUrl && api.resolve(document.thumbnailUrl),
  };
}

async function withPageLinks(response: Promise<DocumentListResponse>): Promise<DocumentListResponse> {
  const page = await response;
  return { ...page, data: page.data.map(withLinks) };
}

export async function updateDocument(id: string, data: Partial<UploadDocumentRequest>): Promise<Document> {
  return withLinks(await api.patch(`${BASE_PATH}/${id}`, data));
}

export async function deleteDocument(id: string): Promise<void> {
  return api.delete(`${BASE_PATH}/${id}`);
}

export async function searchDocuments(query: string, filter?: Omit<DocumentFilter, 'search'>): Promise<DocumentListResponse> {
  return withPageLinks(api.get(`${BASE_PATH}/search`, { q: query, ...filter }));
}

export async function getDocumentUrl(id: string): Promise<{ url: string; expiresAt: string }> {
  const link = await api.get<{ url: string; expiresAt: string }>(`${BASE_PATH}/${id}/url`);
  return { ...link, url: api.resolve(link.url) };
}

export async function linkDocumentToEntity(id: string, entityType: string, entityId: string): Promise<Document> {
  return withLinks(await api.post(`${BASE_PATH}/${id}/link`, { entityType, entityId }));
}

export async function getOcrText(id: string): Promise<{ text: string; confidence: number; status: DocumentStatus; note: string }> {
  return api.get(`${BASE_PATH}/${id}/ocr`);
}

export async function reprocessDocument(id: string): Promise<Document> {
  return withLinks(await api.post(`${BASE_PATH}/${id}/reprocess`));
}

/** Starts a download of the original file. */
export async function downloadDocument(id: string): Promise<void> {
  const { url } = await getDocumentUrl(id);
  window.location.assign(`${url}&download=1`);
}
