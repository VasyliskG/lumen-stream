import '@testing-library/jest-dom/vitest';
import { vi } from 'vitest';

// jsdom has no layout, so sizes never change.
globalThis.ResizeObserver ??= class {
  observe = vi.fn();
  unobserve = vi.fn();
  disconnect = vi.fn();
};
