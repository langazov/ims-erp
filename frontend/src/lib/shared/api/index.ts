import { language, server, t } from '$lib/i18n';
// API Client Base
const API_BASE = import.meta.env.VITE_API_URL || '/api';

/** An error response. The status tells a missing record from a refused change. */
export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number
  ) {
    super(server(message));
    this.name = 'ApiError';
  }
}

/** The text to show for anything that was thrown. */
export function errorMessage(error: unknown, fallback = t('Something went wrong, try again')): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

export type Params = Record<string, string | number | boolean | undefined>;

export interface Page<T> {
  data: T[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
  body?: unknown;
  headers?: Record<string, string>;
  params?: Record<string, string | number | boolean | undefined>;
}

class ApiClient {
  private baseUrl: string;
  private defaultHeaders: Record<string, string>;
  private renewing: Promise<boolean> | null = null;

  /** Gets a new access token. Set by the auth store; returns false if the user must sign in. */
  renewToken: (() => Promise<boolean>) | null = null;

  constructor(baseUrl = API_BASE) {
    this.baseUrl = baseUrl;
    this.defaultHeaders = {
      'Content-Type': 'application/json',
      // For PDFs and emails; error messages are translated here
      'Accept-Language': language,
    };
  }

  private buildUrl(endpoint: string, params?: Record<string, string | number | boolean | undefined>): string {
    let url: URL;
    if (endpoint.startsWith('http')) {
      url = new URL(endpoint);
    } else {
      const baseUrl = this.baseUrl.endsWith('/') ? this.baseUrl.slice(0, -1) : this.baseUrl;
      const normalizedEndpoint = endpoint.startsWith('/') ? endpoint.slice(1) : endpoint;
      url = new URL(`${baseUrl}/${normalizedEndpoint}`, window.location.origin);
    }
    if (params) {
      Object.entries(params).forEach(([key, value]) => {
        if (value !== undefined && value !== '') {
          url.searchParams.set(key, String(value));
        }
      });
    }
    return url.toString();
  }

  private async request<T>(endpoint: string, options: RequestOptions = {}): Promise<T> {
    const response = await this.send(endpoint, options);

    if (response.status === 204) {
      return undefined as T;
    }

    return response.json();
  }

  /** Sends a request. If the access token has expired it is renewed and the request repeated once. */
  private async send(endpoint: string, options: RequestOptions, retry = true): Promise<Response> {
    const { method = 'GET', body, headers = {}, params } = options;
    const requestHeaders = { ...this.defaultHeaders, ...headers };
    const isForm = body instanceof FormData;
    if (isForm) delete requestHeaders['Content-Type']; // the browser adds it with the boundary

    let response: Response;
    try {
      response = await fetch(this.buildUrl(endpoint, params), {
        method,
        headers: requestHeaders,
        body: isForm ? body : body !== undefined ? JSON.stringify(body) : undefined,
        credentials: 'include',
      });
    } catch {
      throw new ApiError(t('The server cannot be reached, check your connection'), 0);
    }
    if (response.ok) return response;

    const signsIn = /^\/auth\/(login|options|authy\/session|refresh|forgot-password|reset-password)/.test(endpoint);
    if (response.status === 401 && retry && !signsIn && this.renewToken) {
      // Several requests can fail at once; they all wait for the same new token
      this.renewing ??= this.renewToken().finally(() => (this.renewing = null));
      if (await this.renewing) return this.send(endpoint, options, false);
    }
    const error = await response.json().catch(() => ({}));
    throw new ApiError(error.message || t('The request failed ({0})', response.status), response.status);
  }

  /** Downloads a file that needs the access token. */
  async download(endpoint: string): Promise<Blob> {
    return (await this.send(endpoint, {})).blob();
  }

  /** The full address of an endpoint, for leaving the application. */
  address(endpoint: string, params?: Record<string, string>): string {
    return this.buildUrl(endpoint, params);
  }

  /** Turns a path sent by the server, such as a document link, into a full address. */
  resolve(path: string): string {
    return new URL(path, new URL(this.baseUrl, window.location.origin)).toString();
  }

  get<T>(endpoint: string, params?: Record<string, string | number | boolean | undefined>): Promise<T> {
    return this.request<T>(endpoint, { method: 'GET', params });
  }

  post<T>(endpoint: string, body?: unknown, options?: Omit<RequestOptions, 'method' | 'body'>): Promise<T> {
    return this.request<T>(endpoint, { method: 'POST', body, ...options });
  }

  put<T>(endpoint: string, body?: unknown, options?: Omit<RequestOptions, 'method' | 'body'>): Promise<T> {
    return this.request<T>(endpoint, { method: 'PUT', body, ...options });
  }

  patch<T>(endpoint: string, body?: unknown, options?: Omit<RequestOptions, 'method' | 'body'>): Promise<T> {
    return this.request<T>(endpoint, { method: 'PATCH', body, ...options });
  }

  delete<T>(endpoint: string, options?: Omit<RequestOptions, 'method'>): Promise<T> {
    return this.request<T>(endpoint, { method: 'DELETE', ...options });
  }

  setAuthToken(token: string) {
    this.defaultHeaders['Authorization'] = `Bearer ${token}`;
  }

  clearAuthToken() {
    delete this.defaultHeaders['Authorization'];
  }
}

export const api = new ApiClient();
export default api;
