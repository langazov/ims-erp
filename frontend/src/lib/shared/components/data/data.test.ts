import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import Pagination from './Pagination.svelte';
import Table from './Table.svelte';

let component: Record<string, unknown> | undefined;

afterEach(() => {
  if (component) unmount(component);
  component = undefined;
  document.body.innerHTML = '';
});

const buttons = () => [...document.querySelectorAll('button')];

describe('Pagination', () => {
  it('asks for another page when it is clicked', () => {
    const pageChange = vi.fn();
    component = mount(Pagination, {
      target: document.body,
      props: { currentPage: 1, totalPages: 3, totalItems: 25, pageSize: 10 },
      events: { pageChange: (event: CustomEvent<number>) => pageChange(event.detail) }
    });
    expect(document.body.textContent).toMatch(/Showing 1 to 10\s+of 25/);
    buttons().find((button) => button.textContent?.trim() === '3')!.click();
    flushSync();
    expect(pageChange).toHaveBeenLastCalledWith(3);
    expect(document.body.textContent).toMatch(/Showing 21 to 25/);
    buttons()[0].click();
    expect(pageChange).toHaveBeenLastCalledWith(2);
  });

  it('starts at page 1 with a new page size', () => {
    const pageChange = vi.fn();
    component = mount(Pagination, {
      target: document.body,
      props: { currentPage: 3, totalPages: 3, totalItems: 25, pageSize: 10 },
      events: { pageChange: (event: CustomEvent<number>) => pageChange(event.detail) }
    });
    const select = document.querySelector('select')!;
    select.value = '50';
    select.dispatchEvent(new Event('change', { bubbles: true }));
    expect(pageChange).toHaveBeenCalledWith(1);
  });
});

describe('Table', () => {
  const names = () => [...document.querySelectorAll('tbody tr')].map((row) => row.querySelector('td')!.textContent!.trim());

  it('sorts the rows by the clicked column', () => {
    component = mount(Table, {
      target: document.body,
      props: {
        columns: [{ key: 'name', label: 'Name' }, { key: 'stock', label: 'Stock', sortable: true }],
        data: [{ id: 1, name: 'b', stock: 10 }, { id: 2, name: 'a', stock: 9 }, { id: 3, name: 'c', stock: null }]
      }
    });
    const stock = document.querySelectorAll('th')[1];
    stock.click();
    flushSync();
    expect(names()).toEqual(['c', 'a', 'b']);
    stock.click();
    flushSync();
    expect(names()).toEqual(['b', 'a', 'c']);
  });
});
