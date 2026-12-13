/**
 * Sets the custom states of an element, which a page matches with `:state(name)`.
 *
 * A browser without custom states, or with the early form that takes only `--` names, gets no
 * states and the element works as before.
 *
 * @param set - The custom states of the element, `undefined` where the platform has none.
 * @param states - Each state name, with whether the element is in it.
 */
export function syncStates(
  set: CustomStateSet | undefined,
  states: Readonly<Record<string, boolean>>,
): void {
  if (!set) {
    return;
  }
  for (const [name, on] of Object.entries(states)) {
    if (!on) {
      set.delete(name);
      continue;
    }
    try {
      set.add(name);
    } catch {
      return;
    }
  }
}
