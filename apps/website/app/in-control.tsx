import { Avatar, Tick } from "./done";
import { Window } from "./window";

// Section 02: where a person steps in, each caught done (the founder,
// 2026-12-11), as one tape of events down Shop's project, as Fable's
// review asked over four cards: the project claimed, a login change undone,
// a refund over the limit approved, a delegation taken back. A row is
// when, who did what, what came of it in a heading and one sentence, and
// the record Zitadel keeps of it: the event's name on the MVP branch, or
// for the undo the login config's versions. Receipts are the paid proof
// (pricing.ts), so the window says events. The story is the hero
// session's (session.ts): Shop, Dana, Priya and the support agent.

type Receipt = {
  /** When, as the tape prints it. */
  at: string;
  title: string;
  line: string;
  did: string;
  who: string;
  letter: string;
  record: string;
};

const RECEIPTS: readonly Receipt[] = [
  {
    at: "2 Dec 09:12",
    title: "Shop's project is in your account",
    line: "Your agent made it before you had an account. You took it over with one link and a passkey.",
    did: "Claimed",
    who: "you",
    letter: "Y",
    record: "claim.completed",
  },
  {
    at: "2 Dec 16:40",
    title: "The login before the last change is back",
    line: "One ask, and your agent undid its last change to the login.",
    did: "Undone",
    who: "your agent",
    letter: "›",
    record: "login config 6 → 5",
  },
  {
    at: "3 Dec 02:14",
    title: "The $900 refund went out",
    line: "Over Shop's $500 limit, it waited for a person. Priya approved it with a passkey.",
    did: "Approved",
    who: "Priya",
    letter: "P",
    record: "authz.approval.answered",
  },
  {
    at: "3 Dec 08:05",
    title: "The support agent no longer acts for Dana",
    line: "Dana took it back in her Shop account. The agent's next call is refused.",
    did: "Revoked",
    who: "Dana",
    letter: "D",
    record: "authz.delegation.revoked",
  },
];

/**
 * The events in one window, a row each. From a laptop up a row reads
 * across: when, who did what, the heading over its sentence, the record.
 * Below, the avatar stands beside when, the heading, its sentence, and who
 * did what with the record.
 */
export function InControl() {
  return (
    <Window title="shop · events">
      <ol className="divide-y divide-window-border">
        {RECEIPTS.map(({ at, title, line, did, who, letter, record }) => (
          <li
            key={record}
            className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2 px-4 py-5 sm:px-6 lg:grid-cols-[6.5rem_13.5rem_minmax(0,1fr)_minmax(0,12rem)] lg:items-start lg:gap-x-6"
          >
            <span className="col-start-2 row-start-1 font-mono text-[0.6875rem] text-text-muted leading-5 lg:col-start-1 lg:pt-1.5">
              {at}
            </span>
            <span className="col-start-1 row-span-4 row-start-1 flex items-start gap-3 lg:col-start-2 lg:row-span-1 lg:items-center">
              <Avatar letter={letter} />
              <span className="hidden items-center gap-1.5 font-medium text-sm text-text-primary leading-5 lg:flex">
                <Tick small />
                {did} by {who}
              </span>
            </span>
            <div className="col-start-2 flex flex-col gap-1 lg:col-start-3 lg:row-start-1">
              <h3 className="text-balance font-heading text-base text-text-primary leading-6 tracking-[-0.01em] lg:text-lg lg:leading-7">
                {title}
              </h3>
              <p className="text-pretty text-sm text-text-secondary leading-6">{line}</p>
            </div>
            <span className="col-start-2 flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 lg:col-start-4 lg:row-start-1 lg:justify-end lg:pt-1.5">
              <span className="flex items-center gap-1.5 whitespace-nowrap font-medium text-text-primary text-xs leading-5 lg:hidden">
                <Tick small />
                {did} by {who}
              </span>
              <code className="min-w-0 truncate font-mono text-[0.6875rem] text-text-muted leading-5">
                {record}
              </code>
            </span>
          </li>
        ))}
      </ol>
    </Window>
  );
}
