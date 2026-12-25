import { mount, tick, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import Select from './Select.svelte';

let component: Record<string, unknown> | undefined;
afterEach(async () => {
  if (component) await unmount(component);
  document.body.innerHTML = '';
});

function open() {
  component = mount(Select, {
    target: document.body,
    props: { id: 's', options: [{ value: 'a', label: 'Apple' }, { value: 'b', label: 'Banana' }], required: true }
  });
  const button = document.querySelector<HTMLButtonElement>('#s')!;
  button.focus(); // a mouse click focuses the button first
  button.click();
  return button;
}
const options = () => [...document.querySelectorAll<HTMLButtonElement>('[role="option"]')];

describe('Select', () => {
  it('stays open after the click that opens it, and takes a choice', async () => {
    const button = open();
    await tick();
    expect(options()).toHaveLength(2);
    options()[1].click();
    await tick();
    expect(button.textContent).toContain('Banana');
    expect(options()).toHaveLength(0);
  });

  it('moves through the options with the arrow keys and closes with Escape', async () => {
    const button = open();
    await tick();
    button.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    await tick();
    expect(document.activeElement).toBe(options()[0]);
    options()[0].dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await tick();
    expect(options()).toHaveLength(0);
    expect(document.activeElement).toBe(button);
  });
});
