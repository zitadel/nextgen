import { Avatar, Tick } from "./done";
import { CARD } from "./stills";

// Section 02: where a person steps in, each caught done (the founder,
// 2026-12-11): the project claimed, a refund over the limit approved, a
// login put back, a delegation taken back. A card is what happened and one
// sentence, over its receipt: who did it and the record Zitadel keeps of it,
// the event's or the operation's name on the MVP branch. The story is the
// hero session's (session.ts): Shop, Dana, Priya and the support agent.

type Control = {
  title: string;
  line: string;
  /** The receipt: what was done, by whom, and Zitadel's record of it. */
  did: string;
  who: string;
  letter: string;
  record: string;
};

const CONTROLS: readonly Control[] = [
  {
    title: "Shop's project is in your account",
    line: "Your agent made the project before you had an account. You took it over with one link and a passkey.",
    did: "Claimed",
    who: "you",
    letter: "Y",
    record: "claim.completed",
  },
  {
    title: "The $900 refund went out",
    line: "Over Shop's $500 limit, it waited for a person. Priya approved it with a passkey.",
    did: "Approved",
    who: "Priya",
    letter: "P",
    record: "authz.approval.answered",
  },
  {
    title: "The login before the last change is back",
    line: "One ask, and your agent undid its last change to the login in one step.",
    did: "Undone",
    who: "your agent",
    letter: "›",
    record: "undoLoginConfig",
  },
  {
    title: "The support agent no longer acts for Dana",
    line: "Dana took it back in her Shop account. The agent's next call is refused.",
    did: "Revoked",
    who: "Dana",
    letter: "D",
    record: "authz.delegation.revoked",
  },
];

/** The four done states, four across from a laptop up, two on a tablet. */
export function InControl() {
  return (
    <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
      {CONTROLS.map(({ title, line, did, who, letter, record }) => (
        <li key={record} className={`${CARD} flex flex-col`}>
          <div className="flex flex-1 flex-col gap-2 px-5 pt-5 pb-6">
            <h3 className="text-balance font-heading text-lg text-text-primary leading-6 tracking-[-0.01em]">
              {title}
            </h3>
            <p className="text-pretty text-sm text-text-secondary leading-6">{line}</p>
          </div>
          {/* The receipt, along the card's foot. */}
          <div className="flex items-center gap-3 border-window-border border-t px-5 py-3">
            <Avatar letter={letter} small />
            <div className="flex min-w-0 flex-col">
              <span className="flex items-center gap-1.5 font-medium text-text-primary text-xs leading-5">
                <Tick small />
                {did} by {who}
              </span>
              <code className="truncate font-mono text-[0.6875rem] text-text-muted leading-4">
                {record}
              </code>
            </div>
          </div>
        </li>
      ))}
    </ul>
  );
}
