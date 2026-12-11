"use client";

import { type KeyboardEvent, useEffect, useRef, useState } from "react";
import { SESSION, SESSION_TITLE, type SessionBeat } from "./session";
import { prefersReducedMotion, useInView } from "./showcase/motion";
import { segment, Window } from "./window";

// The pace, in milliseconds: a character of the ask, the pause after it, a
// call showing and then done, the pause between calls, and how long a
// finished ask holds before the next one types.
const TYPE = 28;
const AFTER_ASK = 400;
const RUNNING = 650;
const BETWEEN = 180;
const AFTER_WORK = 300;
const HOLD = 4600;

type Progress = { typed: number; shown: number; done: number; result: boolean };

/** A beat shown whole: the ask typed, every call done, the result in. */
function whole(beat: SessionBeat): Progress {
  return {
    typed: beat.ask.length,
    shown: beat.calls.length,
    done: beat.calls.length,
    result: true,
  };
}

const START: Progress = { typed: 0, shown: 0, done: 0, result: false };

/**
 * The hero's agent session (session.ts): a window on the fan with a tab per
 * ask. The ask types out at the agent's prompt (›), each call to Zitadel's
 * MCP server ticks in, then what came of it; it holds and the next ask
 * plays, only while the window is in view. Choosing a tab stops the round
 * and plays that ask. Every ask stands in one place, the inactive ones
 * hidden, so the window never changes height. The server renders the first
 * ask whole, for crawlers and without script, and every ask's words are in
 * the page; with reduced motion a tab shows its ask whole and nothing plays.
 */
export function AgentSession() {
  const root = useRef<HTMLDivElement>(null);
  const tabRow = useRef<HTMLDivElement>(null);
  const tabs = useRef<(HTMLButtonElement | null)[]>([]);
  const inView = useInView(root, 0.3);
  const [motion, setMotion] = useState(false);
  const [round, setRound] = useState(true);
  const [active, setActive] = useState(0);
  const [progress, setProgress] = useState<Progress>(whole(SESSION[0] as SessionBeat));
  const beat = SESSION[active] as SessionBeat;

  // With motion, the first ask starts from its first character before
  // anyone sees it.
  useEffect(() => {
    if (!prefersReducedMotion()) {
      setMotion(true);
      setProgress(START);
    } else {
      setRound(false);
    }
  }, []);

  // One step at a time, so leaving the view holds the session where it is.
  useEffect(() => {
    if (!motion || !inView) {
      return;
    }
    const { typed, shown, done, result } = progress;
    let next: [number, () => void] | undefined;
    if (typed < beat.ask.length) {
      next = [TYPE, () => setProgress({ ...progress, typed: typed + 1 })];
    } else if (done < shown) {
      next = [RUNNING, () => setProgress({ ...progress, done: done + 1 })];
    } else if (shown < beat.calls.length) {
      next = [
        shown === 0 ? AFTER_ASK : BETWEEN,
        () => setProgress({ ...progress, shown: shown + 1 }),
      ];
    } else if (!result) {
      next = [AFTER_WORK, () => setProgress({ ...progress, result: true })];
    } else if (round) {
      next = [
        HOLD,
        () => {
          setActive((active + 1) % SESSION.length);
          setProgress(START);
        },
      ];
    }
    if (!next) {
      return;
    }
    const [wait, step] = next;
    const timer = setTimeout(step, wait);
    return () => clearTimeout(timer);
  }, [motion, inView, round, active, beat, progress]);

  // The active tab scrolls into the row's view where the row is narrower
  // than its tabs, without moving the page.
  useEffect(() => {
    const row = tabRow.current;
    const tab = tabs.current[active];
    if (row && tab && row.scrollWidth > row.clientWidth) {
      row.scrollTo({ left: tab.offsetLeft - row.offsetLeft - 8, behavior: "smooth" });
    }
  }, [active]);

  const choose = (index: number) => {
    setRound(false);
    setActive(index);
    setProgress(motion ? START : whole(SESSION[index] as SessionBeat));
  };

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
    if (step === 0) {
      return;
    }
    event.preventDefault();
    const index = (active + step + SESSION.length) % SESSION.length;
    choose(index);
    tabs.current[index]?.focus();
  };

  return (
    <div ref={root}>
      <Window title={SESSION_TITLE}>
        <div
          ref={tabRow}
          role="tablist"
          aria-label="What you can ask your agent"
          onKeyDown={onKeyDown}
          className="flex gap-1 overflow-x-auto border-window-border border-b px-3 py-2 [scrollbar-width:none] sm:px-4"
        >
          {SESSION.map(({ label }, index) => (
            <button
              key={label}
              ref={(element) => {
                tabs.current[index] = element;
              }}
              type="button"
              role="tab"
              id={`session-tab-${index}`}
              aria-selected={index === active}
              aria-controls="session-panel"
              tabIndex={index === active ? 0 : -1}
              onClick={() => choose(index)}
              className={`shrink-0 whitespace-nowrap ${segment(index === active)}`}
            >
              {label}
            </button>
          ))}
        </div>
        <div
          id="session-panel"
          role="tabpanel"
          aria-labelledby={`session-tab-${active}`}
          className="grid px-5 pt-4 pb-5 font-mono text-xs leading-5 md:px-6 md:pt-5 md:pb-6 md:text-[0.8125rem]"
        >
          {SESSION.map((each, index) => (
            <Beat
              key={each.label}
              beat={each}
              progress={index === active ? progress : whole(each)}
              hidden={index !== active}
              caret={motion && index === active}
            />
          ))}
        </div>
      </Window>
    </div>
  );
}

/**
 * One ask as far as it has played: the ask at the prompt, the calls, the
 * result. Hidden, it still holds its room, so the tallest sets the window's
 * height.
 */
function Beat({
  beat,
  progress,
  hidden,
  caret,
}: {
  beat: SessionBeat;
  progress: Progress;
  hidden: boolean;
  caret: boolean;
}) {
  const { typed, shown, done, result } = progress;
  return (
    <div
      aria-hidden={hidden || undefined}
      className={`flex flex-col [grid-area:1/1] ${hidden ? "invisible" : ""}`}
    >
      <p className="flex text-text-primary">
        <span aria-hidden="true" className="w-[2ch] shrink-0 select-none text-text-muted">
          ›
        </span>
        <span className="min-w-0">
          <span className="sr-only">You: {beat.ask}</span>
          <span aria-hidden="true">
            {beat.ask.slice(0, typed)}
            {caret && typed < beat.ask.length && <span className="caret ml-px" />}
            <span className="invisible">{beat.ask.slice(typed)}</span>
          </span>
        </span>
      </p>
      <ol aria-label="What your agent called" className="mt-3 flex flex-col gap-2">
        {beat.calls.map((call, index) => (
          <li
            // biome-ignore lint/suspicious/noArrayIndexKey: an ask's fixed calls
            key={index}
            className={`flex transition-opacity duration-300 motion-reduce:transition-none ${
              index < shown ? "opacity-100" : "opacity-0"
            }`}
          >
            <span aria-hidden="true" className="w-[2ch] shrink-0 select-none text-text-muted">
              {index < done ? "✓" : "·"}
            </span>
            <span className="min-w-0">
              <span className="text-text-primary">
                {call.local ? (
                  call.name
                ) : (
                  <>
                    <span className="text-text-muted">zitadel · </span>
                    {call.name}
                  </>
                )}
              </span>
              <span className="block text-text-muted">{call.note}</span>
            </span>
          </li>
        ))}
      </ol>
      <p
        className={`mt-4 border-window-border border-t pt-4 font-sans text-sm text-text-secondary leading-6 transition-opacity duration-300 motion-reduce:transition-none ${
          result ? "opacity-100" : "opacity-0"
        }`}
      >
        {beat.result}
      </p>
    </div>
  );
}
