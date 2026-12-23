import { describe, expect, it } from 'vitest';
import { excerpt, fileProblem, formatFileSize, matches, MAX_FILE_SIZE, statusVariant, typeLabel } from './format';

describe('document format', () => {
  it('formats sizes', () => {
    expect(formatFileSize(0)).toBe('0 Bytes');
    expect(formatFileSize(1536)).toBe('1.5 KB');
    expect(formatFileSize(5 * 1024 ** 4)).toBe('5120 GB');
  });

  it('checks files before they are uploaded', () => {
    expect(fileProblem({ name: 'Scan.PDF', size: 10 })).toBe('');
    expect(fileProblem({ name: 'page.html', size: 10 })).toContain('not supported');
    expect(fileProblem({ name: 'pdf', size: 10 })).toContain('not supported');
    expect(fileProblem({ name: 'a.pdf', size: 0 })).toContain('empty');
    expect(fileProblem({ name: 'a.pdf', size: MAX_FILE_SIZE + 1 })).toContain('larger');
  });

  it('marks matches as text, never as HTML', () => {
    expect(matches('<b>Acme</b> acme', 'acme')).toEqual([
      { text: '<b>', match: false },
      { text: 'Acme', match: true },
      { text: '</b> ', match: false },
      { text: 'acme', match: true }
    ]);
    expect(matches('a(b', '(')).toHaveLength(3);
    expect(matches('text', ' ')).toEqual([{ text: 'text', match: false }]);
  });

  it('shows the text around a match', () => {
    expect(excerpt({ ocrText: `${'x'.repeat(100)}Total${'y'.repeat(100)}` }, 'total')).toMatch(/^…x{40}Totaly+…$/);
    expect(excerpt({ ocrText: null }, 'total')).toBe('');
  });

  it('names types and statuses', () => {
    expect(typeLabel('receipt')).toBe('Receipt');
    expect(typeLabel('unknown')).toBe('unknown');
    expect(statusVariant('processed')).toBe('green');
  });
});
