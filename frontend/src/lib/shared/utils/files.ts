import type { Page } from '../api';

/** Saves a file from the browser. */
export function saveFile(name: string, content: Blob | string, type = 'text/plain;charset=utf-8'): void {
  const url = URL.createObjectURL(typeof content === 'string' ? new Blob([content], { type }) : content);
  const link = document.createElement('a');
  link.href = url;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/**
 * Writes rows as CSV or, with a tab as delimiter, TSV. Text that a spreadsheet would run
 * as a formula gets a leading quote.
 */
export function toCsv(rows: (string | number | null | undefined)[][], delimiter = ','): string {
  return rows
    .map((row) =>
      row
        .map((value) => {
          let text = String(value ?? '');
          if (typeof value === 'string' && /^[=+\-@\t\r]/.test(text) && !/^[+-]?[\d\s().-]+$/.test(text)) text = `'${text}`;
          return /["\r\n]/.test(text) || text.includes(delimiter) ? `"${text.replace(/"/g, '""')}"` : text;
        })
        .join(delimiter)
    )
    .join('\r\n');
}

/** Reads CSV or TSV, including quoted fields with line breaks and doubled quotes. */
export function parseCsv(text: string, delimiter = ','): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let field = '';
  let quoted = false;
  const input = text.replace(/^\uFEFF/, '');
  for (let i = 0; i < input.length; i++) {
    const char = input[i];
    if (quoted) {
      if (char !== '"') field += char;
      else if (input[i + 1] === '"') field += input[++i];
      else quoted = false;
    } else if (char === '"' && field.trim() === '') {
      field = '';
      quoted = true;
    } else if (char === delimiter) {
      row.push(field.trim());
      field = '';
    } else if (char === '\n') {
      row.push(field.trim());
      rows.push(row);
      row = [];
      field = '';
    } else {
      field += char;
    }
  }
  if (field || row.length) rows.push([...row, field.trim()]);
  return rows.filter((cells) => cells.some(Boolean));
}

/** Loads every page of a list, for exports and for choosing from all records. */
export async function loadAll<T>(getPage: (page: number, pageSize: number) => Promise<Page<T>>): Promise<T[]> {
  const pageSize = 100;
  const first = await getPage(1, pageSize);
  const all = [...first.data];
  for (let page = 2; page <= first.totalPages; page++) all.push(...(await getPage(page, pageSize)).data);
  return all;
}
