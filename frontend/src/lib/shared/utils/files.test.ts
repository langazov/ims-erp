import { describe, expect, it } from 'vitest';
import { loadAll, parseCsv, toCsv } from './files';

describe('CSV', () => {
  it('reads back what it writes', () => {
    const rows = [['Name', 'Note'], ['Smith, "Bob"', 'two\nlines'], ['Ана', '']];
    expect(parseCsv(toCsv(rows))).toEqual(rows);
    expect(parseCsv(toCsv(rows, '\t'), '\t')).toEqual(rows);
  });
  it('disarms formulas but keeps phone numbers and amounts', () => {
    expect(toCsv([['=1+1', '+359 88 123', -5, '-5']])).toBe("'=1+1,+359 88 123,-5,-5");
  });
  it('ignores a byte order mark, blank lines and Windows line ends', () => {
    expect(parseCsv('\uFEFFa,b\r\n\r\n1,2\r\n')).toEqual([['a', 'b'], ['1', '2']]);
  });
});

it('loads all pages', async () => {
  const items = Array.from({ length: 250 }, (_, i) => i);
  const all = await loadAll(async (page, pageSize) => ({
    data: items.slice((page - 1) * pageSize, page * pageSize), total: 250, page, pageSize, totalPages: 3
  }));
  expect(all).toEqual(items);
});
