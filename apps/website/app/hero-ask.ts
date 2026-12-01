// Which of the start window's asks is being typed (typed-ask.tsx), told to
// the hero's title (hero-subject.tsx), so the word it ends on changes with
// the ask beside it: one clock for the hero, never two.

/** The event the start window sends as it starts an ask, its place in the list as the detail. */
export const askEvent = "zitadel-hero-ask";

/** Tells the page which ask the start window now types, by its place in the list. */
export function announceAsk(index: number) {
  window.dispatchEvent(new CustomEvent(askEvent, { detail: index }));
}
