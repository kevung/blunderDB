/**
 * Go returns nil for "nothing found" where the generated binding promises a
 * value. A test that stands for that nil retypes the mock with this: the same
 * mock, allowed to resolve null.
 *
 * @template {unknown[]} A
 * @template R
 * @param {import('vitest').Mock<(...args: A) => Promise<R>>} binding a vi.mocked binding
 * @returns {import('vitest').Mock<(...args: A) => Promise<R | null>>}
 */
export function mayResolveNull(binding) {
    return /** @type {import('vitest').Mock<(...args: A) => Promise<R | null>>} */ (binding);
}
