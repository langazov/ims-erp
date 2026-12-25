import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError, errorMessage } from './index';

const reply = (status: number, body: unknown = {}) => new Response(status === 204 ? null : JSON.stringify(body), { status });
const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => vi.stubGlobal('fetch', fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  api.renewToken = null;
  api.clearAuthToken();
  vi.unstubAllGlobals();
});

describe('API client', () => {
  it('renews an expired token once for several requests and repeats them', async () => {
    api.setAuthToken('old');
    fetchMock.mockImplementation(async (_, init) => {
      const token = (init?.headers as Record<string, string>).Authorization;
      return token === 'Bearer new' ? reply(200, { ok: true }) : reply(401, { message: 'expired' });
    });
    const renew = vi.fn(async () => {
      api.setAuthToken('new');
      return true;
    });
    api.renewToken = renew;
    await expect(Promise.all([api.get('/clients'), api.get('/orders')])).resolves.toEqual([{ ok: true }, { ok: true }]);
    expect(renew).toHaveBeenCalledTimes(1);
  });

  it('does not repeat for ever when the new token is refused too', async () => {
    fetchMock.mockImplementation(async () => reply(401, { message: 'no' }));
    api.renewToken = vi.fn(async () => true);
    await expect(api.get('/clients')).rejects.toMatchObject({ status: 401, message: 'no' });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('does not renew for a wrong password', async () => {
    fetchMock.mockImplementation(async () => reply(401, { message: 'wrong password' }));
    api.renewToken = vi.fn(async () => true);
    await expect(api.post('/auth/login?tenantId=1', {})).rejects.toThrow('wrong password');
    expect(api.renewToken).not.toHaveBeenCalled();
  });

  it('keeps the status and message of an error', async () => {
    fetchMock.mockResolvedValueOnce(reply(409, { message: 'taken' }));
    const error = await api.post<never>('/clients', {}).catch((e: unknown) => e as ApiError);
    expect(error).toBeInstanceOf(ApiError);
    expect([error.status, errorMessage(error)]).toEqual([409, 'taken']);
    fetchMock.mockRejectedValueOnce(new TypeError('failed'));
    await expect(api.get('/clients')).rejects.toMatchObject({ status: 0 });
  });

  it('sends files without a JSON content type and drops empty filters', async () => {
    fetchMock.mockImplementation(async () => reply(204));
    await api.post('/documents', new FormData());
    expect((fetchMock.mock.calls[0][1]?.headers as Record<string, string>)['Content-Type']).toBeUndefined();
    await api.get('/clients', { search: '', page: 2, status: undefined });
    expect(String(fetchMock.mock.calls[1][0])).toMatch(/\/clients\?page=2$/);
  });
});
