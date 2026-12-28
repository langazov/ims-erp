// jsdom has no layout, so nothing in it ever changes size
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
