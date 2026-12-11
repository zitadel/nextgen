import type { ReactNode } from "react";
import { CARD } from "./card";

// The front page's moment of success: every picture ends where the ask
// worked, signed in, connected, approved (the founder, 2026-12-11), and
// says so in a small card with a tick in the theme's success ink, the ink
// the copy button and Choose a version mark a done state with.

const TICK_SIZES = {
  sm: ["size-4", "size-2.5"],
  md: ["size-6", "size-3.5"],
  lg: ["size-8", "size-4"],
} as const;

/** A tick in a green disc, the success ink. */
export function Tick({
  small = false,
  size = small ? "sm" : "md",
}: {
  small?: boolean;
  size?: keyof typeof TICK_SIZES;
}) {
  const [disc, mark] = TICK_SIZES[size];
  return (
    <span
      aria-hidden="true"
      className={`flex shrink-0 items-center justify-center rounded-full bg-success text-background ${disc}`}
    >
      <svg aria-hidden="true" viewBox="0 0 16 16" fill="none" className={mark}>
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
 * beside a line in the primary ink and a quiet note. `large` is the asks'
 * size, where the card is what a reader looks for first.
 */
export function DoneCard({
  title,
  note,
  mark,
  large = false,
  className = "",
}: {
  title: ReactNode;
  note?: ReactNode;
  mark?: ReactNode;
  large?: boolean;
  className?: string;
}) {
  return (
    <div
      className={`${CARD} flex items-center ${large ? "gap-4 px-5 py-4" : "gap-3 px-4 py-3"} ${className}`}
    >
      {mark ?? <Tick size={large ? "lg" : "md"} />}
      <div className="min-w-0">
        <p
          className={`font-medium text-text-primary ${large ? "text-base leading-6" : "text-sm leading-5"}`}
        >
          {title}
        </p>
        {note && (
          <div className={`text-text-muted ${large ? "text-sm leading-6" : "text-xs leading-5"}`}>
            {note}
          </div>
        )}
      </div>
    </div>
  );
}

/** A person or an agent as a letter in a circle, in the theme's ink. */
export function Avatar({
  letter,
  small = false,
  large = false,
}: {
  letter: string;
  small?: boolean;
  large?: boolean;
}) {
  return (
    <span
      aria-hidden="true"
      className={`flex shrink-0 items-center justify-center rounded-full bg-tint/[0.08] font-semibold text-text-primary ${
        small ? "size-6 text-[0.625rem]" : large ? "size-10 text-sm" : "size-8 text-xs"
      }`}
    >
      {letter}
    </span>
  );
}
