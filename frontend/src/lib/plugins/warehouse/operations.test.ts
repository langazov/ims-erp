import { describe, expect, it } from 'vitest';
import { quantityProblem } from './operations';

describe('quantityProblem', () => {
  it.each([
    ['receipt', 5, true],
    ['receipt', 0, false],
    ['issue', -1, false],
    ['transfer', 1.5, false],
    ['adjustment', -3, true],
    ['adjustment', 0, false],
    ['count', 0, true],
    ['count', -1, false],
    ['receipt', NaN, false]
  ] as const)('%s of %d is allowed: %s', (type, quantity, allowed) => {
    expect(quantityProblem(type, quantity) === '').toBe(allowed);
  });
});
