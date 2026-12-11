import type { ReactNode } from "react";
import { CARD } from "./card";

// The front page's moment of success: every picture ends where the ask
// worked, signed in, connected, approved (the founder, 2026-12-11), and
// says so in a small card with a tick in the theme's success ink, the ink
// the copy button and Choose a version mark a done state with.

/** A tick in a green disc, the success ink. */
export function Tick({ small = false }: { small?: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={`flex shrink-0 items-center justify-center rounded-full bg-success text-background ${
        small ? "size-4" : "size-6"
      }`}
    >
      <svg
        aria-hidden="true"
        viewBox="0 0 16 16"
        fill="none"
        className={small ? "size-2.5" : "size-3.5"}
      >
        <path
          d="m3.5 8.5 3 3 6-7"
          stroke="currentColor"
          strokeWidth="2.2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
    </span>
  );
}

/**
 * What came of an ask, as a card: a tick, or the mark of who it is about,
 * beside a line in the primary ink and a quiet note.
 */
export function DoneCard({
  title,
  note,
  mark,
  className = "",
}: {
  title: ReactNode;
  note?: ReactNode;
  mark?: ReactNode;
  className?: string;
}) {
  return (
    <div className={`${CARD} flex items-center gap-3 px-4 py-3 ${className}`}>
      {mark ?? <Tick />}
      <div className="min-w-0">
        <p className="font-medium text-sm text-text-primary leading-5">{title}</p>
        {note && <div className="text-text-muted text-xs leading-5">{note}</div>}
      </div>
    </div>
  );
}

/** A person or an agent as a letter in a circle, in the theme's ink. */
export function Avatar({ letter, small = false }: { letter: string; small?: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={`flex shrink-0 items-center justify-center rounded-full bg-tint/[0.08] font-semibold text-text-primary ${
        small ? "size-6 text-[0.625rem]" : "size-8 text-xs"
      }`}
    >
      {letter}
    </span>
  );
}
