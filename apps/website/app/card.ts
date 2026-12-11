// A card: a window's surface with no title bar. Its own module, so a client
// component that draws a card (agent-session.tsx through done.tsx) does not
// pull the login previews (stills.tsx) into its bundle.
export const CARD = "rounded-xl border border-window-border bg-window shadow-(--window-shadow)";
