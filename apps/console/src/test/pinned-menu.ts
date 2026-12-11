import { expect } from "vitest";

/**
 * A list pins its row menu to the card's right edge: the "Actions" head and the
 * menu's cell both carry the sticky classes. jsdom loads no Tailwind, so the
 * classes are the contract. `trigger` is a row's menu button.
 */
export function expectPinnedMenu(head: HTMLElement, trigger: HTMLElement) {
  expect(head).toHaveClass("sticky", "right-0");
  expect(trigger.closest("td")).toHaveClass("sticky", "right-0");
}
