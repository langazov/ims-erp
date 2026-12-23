import { describe, expect, it, vi } from 'vitest';
import { latest } from './latest';

describe('latest', () => {
  it('drops an older answer that arrives after a newer one', async () => {
    const newest = latest();
    const seen = vi.fn();
    let answerOld!: (value: string) => void;
    void newest(new Promise<string>((resolve) => (answerOld = resolve))).then(seen);
    await newest(Promise.resolve('new')).then(seen);
    answerOld('old');
    await new Promise((resolve) => setTimeout(resolve));
    expect(seen.mock.calls).toEqual([['new']]);
  });

  it('passes on the error of the newest request only', async () => {
    const newest = latest();
    const old = vi.fn();
    void newest(Promise.reject(new Error('old'))).catch(old);
    await expect(newest(Promise.reject(new Error('new')))).rejects.toThrow('new');
    expect(old).not.toHaveBeenCalled();
  });
});
