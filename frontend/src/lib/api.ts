// A small typed client for the Pehli Saans API. Every write carries an
// Idempotency-Key so a retried request replays instead of acting twice, and
// an X-Device-ID so the audit trail records the recording device (USR-002).

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly requestId?: string;

  constructor(status: number, code: string, message: string, requestId?: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.requestId = requestId;
  }

  /** The request never reached the server (offline, DNS, refused). */
  get network(): boolean {
    return this.status === 0;
  }
}

const TOKEN_KEY = 'pehli.token';
const DEVICE_KEY = 'pehli.device';

export function newId(): string {
  return globalThis.crypto?.randomUUID?.() ?? `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
}

export function deviceId(): string {
  try {
    let id = localStorage.getItem(DEVICE_KEY);
    if (!id) {
      id = `web-${newId().slice(0, 8)}`;
      localStorage.setItem(DEVICE_KEY, id);
    }
    return id;
  } catch {
    return 'web-ephemeral';
  }
}

export function getToken(): string | null {
  try {
    return sessionStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
}

export function setToken(token: string | null): void {
  if (token) sessionStorage.setItem(TOKEN_KEY, token);
  else sessionStorage.removeItem(TOKEN_KEY);
}

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT';
  body?: unknown;
  rawBody?: Blob;
  contentType?: string;
  idempotencyKey?: string;
  signal?: AbortSignal;
  accept?: 'json' | 'blob' | 'text';
}

function headers(opts: RequestOptions): Headers {
  const h = new Headers({ 'X-Device-ID': deviceId() });
  const token = getToken();
  if (token) h.set('Authorization', `Bearer ${token}`);
  if (opts.rawBody) h.set('Content-Type', opts.contentType ?? opts.rawBody.type);
  else if (opts.body !== undefined) h.set('Content-Type', 'application/json');
  if ((opts.method ?? 'GET') === 'POST') h.set('Idempotency-Key', opts.idempotencyKey ?? newId());
  return h;
}

export async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const url = path.startsWith('/api/') || path.startsWith('/health') ? path : `/api/v1${path}`;
  let res: Response;
  try {
    res = await fetch(url, {
      method: opts.method ?? 'GET',
      headers: headers(opts),
      body: opts.rawBody ?? (opts.body !== undefined ? JSON.stringify(opts.body) : undefined),
      signal: opts.signal,
    });
  } catch (err) {
    if ((err as Error).name === 'AbortError') throw err;
    throw new ApiError(0, 'NETWORK', 'The ward server cannot be reached.');
  }
  if (!res.ok) {
    let code = `HTTP_${res.status}`;
    let message = res.statusText || 'Request failed.';
    let requestId = res.headers.get('X-Request-ID') ?? undefined;
    try {
      const data = (await res.json()) as { error?: { code?: string; message?: string }; requestId?: string };
      code = data.error?.code ?? code;
      message = data.error?.message ?? message;
      requestId = data.requestId ?? requestId;
    } catch {
      /* not JSON */
    }
    throw new ApiError(res.status, code, message, requestId);
  }
  if (opts.accept === 'blob') return (await res.blob()) as T;
  if (opts.accept === 'text') return (await res.text()) as T;
  return (await res.json()) as T;
}

export const get = <T>(path: string, signal?: AbortSignal) => request<T>(path, { signal });

export const post = <T>(path: string, body: unknown, idempotencyKey?: string) =>
  request<T>(path, { method: 'POST', body, idempotencyKey });

/** Human wording for an error, never a raw stack or code alone. */
export function describeError(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.network) return 'The ward server cannot be reached. Entries are kept on this device.';
    if (err.status === 401) return 'Sign in with your ward token to continue.';
    if (err.status === 403) return err.message || 'Your role cannot do this.';
    if (err.status === 429) return 'Too many requests. Wait a moment and try again.';
    return err.message;
  }
  return err instanceof Error ? err.message : 'Something went wrong.';
}
