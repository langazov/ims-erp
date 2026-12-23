import { get } from 'svelte/store';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { goto, page, startRouter } from './index';

let stop: () => void;

beforeEach(() => {
  window.scrollTo = vi.fn() as unknown as typeof window.scrollTo;
  stop = startRouter();
});

afterEach(() => {
  stop();
  document.body.innerHTML = '';
});

function click(html: string, init: MouseEventInit = {}): MouseEvent {
  document.body.innerHTML = html;
  const event = new MouseEvent('click', { bubbles: true, cancelable: true, button: 0, ...init });
  // Keep jsdom from trying a real navigation for the links the router leaves alone
  window.addEventListener('click', (e) => e.preventDefault(), { once: true });
  const spy = vi.spyOn(event, 'preventDefault');
  document.querySelector('a')!.dispatchEvent(event);
  spy.mockRestore();
  return event;
}

describe('router', () => {
  it('updates url and params on goto', async () => {
    await goto('/clients/42?tab=credit');
    expect(get(page).params).toEqual({ id: '42' });
    expect(get(page).url.searchParams.get('tab')).toBe('credit');
    expect(window.location.pathname).toBe('/clients/42');
  });

  it('redirects / to the dashboard', async () => {
    await goto('/');
    expect(window.location.pathname).toBe('/dashboard');
    expect(get(page).route?.pattern).toBe('/dashboard');
  });

  it('marks only sign-in pages as public', async () => {
    await goto('/login');
    expect(get(page).isPublic).toBe(true);
    await goto('/clients');
    expect(get(page).isPublic).toBe(false);
  });

  it('has no route for an unknown path', async () => {
    await goto('/does-not-exist');
    expect(get(page).route).toBeNull();
  });

  it('handles internal link clicks without a page load', async () => {
    await goto('/clients');
    click('<a href="/orders/new"><span>New</span></a>');
    expect(get(page).route?.pattern).toBe('/orders/new');
  });

  it.each([
    ['modified clicks', '<a href="/orders">x</a>', { metaKey: true }],
    ['new-tab links', '<a href="/orders" target="_blank">x</a>', {}],
    ['downloads', '<a href="/orders" download>x</a>', {}],
    ['external links', '<a href="https://example.com/orders">x</a>', {}]
  ])('leaves %s to the browser', async (_name, html, init) => {
    await goto('/clients');
    click(html, init);
    expect(get(page).route?.pattern).toBe('/clients');
  });

  it('follows back navigation', async () => {
    await goto('/clients');
    await goto('/orders');
    const popped = new Promise((resolve) => window.addEventListener('popstate', resolve, { once: true }));
    window.history.back();
    await popped;
    expect(get(page).route?.pattern).toBe('/clients');
  });
});
