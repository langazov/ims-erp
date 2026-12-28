/**
 * Shows the rows of a table as cards while its columns do not fit next to each other,
 * so that no column is out of sight. The cards take their labels from the header.
 */
export function fitTable(table: HTMLTableElement) {
  const box = table.parentElement!;
  let frame = 0;
  let width = -1;

  function label() {
    const heads = [...table.querySelectorAll<HTMLElement>(':scope > thead th')].map((th) => th.textContent?.trim() ?? '');
    for (const row of table.querySelectorAll<HTMLTableRowElement>(':scope > tbody > tr')) {
      let column = 0;
      for (const cell of row.cells) {
        const text = cell.colSpan === 1 ? (heads[column] ?? '') : '';
        if (cell.dataset.label !== text) cell.dataset.label = text;
        column += cell.colSpan;
      }
    }
  }

  function fit() {
    label();
    table.classList.remove('stacked');
    const style = getComputedStyle(box);
    const room = box.clientWidth - parseFloat(style.paddingLeft || '0') - parseFloat(style.paddingRight || '0');
    table.classList.toggle('stacked', table.scrollWidth > room + 1 || table.offsetWidth > room + 1);
    width = box.clientWidth;
  }

  function later() {
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(fit);
  }

  table.classList.add('fit-table');
  fit();

  const resized = new ResizeObserver(() => box.clientWidth !== width && later());
  resized.observe(box);
  const changed = new MutationObserver(later);
  changed.observe(table, { childList: true, characterData: true, subtree: true });
  // Text gets another width once its font is there
  void document.fonts?.ready.then(later);

  return {
    destroy() {
      cancelAnimationFrame(frame);
      resized.disconnect();
      changed.disconnect();
    }
  };
}
