"use client";

import { type FocusEvent, type KeyboardEvent, useEffect, useRef, useState } from "react";
import { DoneCard } from "./done";
import { SESSION, SESSION_TITLE, type SessionBeat, type SessionCall } from "./session";
import { prefersReducedMotion, useInView } from "./showcase/motion";
import { BAR_BUTTON, segment, Window } from "./window";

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

function finished(beat: SessionBeat, { typed, done, result }: Progress): boolean {
  return typed === beat.ask.length && done === beat.calls.length && result;
}

/**
 * The hero's agent session (session.ts): a window on the fan with a tab per
 * ask. The ask types out at the agent's prompt (›), each call to Zitadel's
 * MCP server ticks in, then what came of it; it holds and the next ask
 * plays, only while the window is in view. The pointer over the window, or
 * focus in it, keeps the ask it is on; the bar's button pauses the session
 * and plays it again (WCAG 2.2.2). Choosing a tab stops the round and plays
 * that ask. Every ask stands in one place, the inactive ones hidden, so the
 * window never changes height. The server renders the first ask whole, for
 * crawlers and without script, and every ask's words are in the page; with
 * reduced motion a tab shows its ask whole and nothing plays. Once an
 * ask's result is in, the card of what it ended in rises on the window's
 * lower edge: signed in, allowed, answered (the founder, 2026-12-11).
 */
export function AgentSession() {
  const root = useRef<HTMLDivElement>(null);
  const tabRow = useRef<HTMLDivElement>(null);
  const tabs = useRef<(HTMLButtonElement | null)[]>([]);
  const inView = useInView(root, 0.3);
  const [motion, setMotion] = useState(false);
  // The cards show only once the page runs, so the server's finished first
  // ask never flashes a card that the first frame then takes away.
  const [ready, setReady] = useState(false);
  const [round, setRound] = useState(true);
  const [paused, setPaused] = useState(false);
  const [pointer, setPointer] = useState(false);
  const [focus, setFocus] = useState(false);
  const [fade, setFade] = useState({ start: false, end: false });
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
    setReady(true);
  }, []);

  // One step at a time, so leaving the view holds the session where it is.
  useEffect(() => {
    if (!motion || !inView || paused) {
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
    } else if (round && !pointer && !focus) {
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
  }, [motion, inView, paused, round, pointer, focus, active, beat, progress]);

  // The active tab scrolls into the row's view where the row is narrower
  // than its tabs, without moving the page.
  useEffect(() => {
    const row = tabRow.current;
    const tab = tabs.current[active];
    if (row && tab && row.scrollWidth > row.clientWidth) {
      row.scrollTo({ left: tab.offsetLeft - row.offsetLeft - 8, behavior: "smooth" });
    }
  }, [active]);

  // Where tabs run past either end of the row, it fades out there, so a cut
  // tab reads as more to scroll to.
  useEffect(() => {
    const row = tabRow.current;
    if (!row) {
      return;
    }
    const measure = () =>
      setFade({
        start: row.scrollLeft > 1,
        end: row.scrollLeft + row.clientWidth < row.scrollWidth - 1,
      });
    measure();
    row.addEventListener("scroll", measure, { passive: true });
    const observer = new ResizeObserver(measure);
    observer.observe(row);
    return () => {
      row.removeEventListener("scroll", measure);
      observer.disconnect();
    };
  }, []);

  // Playing: the round going, or the chosen ask still typing.
  const playing = motion && !paused && (round || !finished(beat, progress));
  const toggle = () => {
    if (playing) {
      setPaused(true);
    } else {
      setPaused(false);
      setRound(true);
    }
  };

  const onBlur = (event: FocusEvent<HTMLDivElement>) => {
    if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
      setFocus(false);
    }
  };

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
    // biome-ignore lint/a11y/noStaticElementInteractions: hover and focus only hold the round; the bar's button pauses it
    <div
      ref={root}
      className="relative"
      onPointerEnter={(event) => setPointer(event.pointerType === "mouse")}
      onPointerLeave={() => setPointer(false)}
      onFocus={() => setFocus(true)}
      onBlur={onBlur}
    >
      <Window
        title={SESSION_TITLE}
        end={
          motion ? (
            <button type="button" onClick={toggle} className={`${BAR_BUTTON} text-text-secondary`}>
              {playing ? <PauseIcon /> : <PlayIcon />}
              <span>{playing ? "Pause" : "Play"}</span>
            </button>
          ) : undefined
        }
      >
        <div
          ref={tabRow}
          role="tablist"
          aria-label="What you can ask your agent"
          onKeyDown={onKeyDown}
          style={
            fade.start || fade.end
              ? {
                  maskImage: `linear-gradient(to right, ${fade.start ? "transparent, #000 3rem" : "#000"}, ${
                    fade.end ? "#000 calc(100% - 3rem), transparent" : "#000"
                  })`,
                }
              : undefined
          }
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
              className={`min-h-8 shrink-0 whitespace-nowrap ${segment(index === active)}`}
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
      {/* Every ask's card stacked in one place, so the widest sets the
          room; only the playing ask's shows, once its result is in. The
          result says the same, so a screen reader skips the cards. */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute right-3 -bottom-8 grid max-w-[calc(100%-1.5rem)] justify-items-end sm:right-6 xl:-right-8"
      >
        {SESSION.map((each, index) => (
          <DoneCard
            key={each.label}
            title={each.done.title}
            note={each.done.note}
            className={`transition duration-500 [grid-area:1/1] motion-reduce:transition-none ${
              ready && index === active && progress.result
                ? "translate-y-0 opacity-100"
                : "translate-y-2 opacity-0"
            }`}
          />
        ))}
      </div>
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
                <CallName call={call} />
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

/**
 * Who made a call: Zitadel's MCP server (zitadel · name), the agent in the
 * repo (the name alone) or a person (you · name).
 */
function CallName({ call }: { call: SessionCall }) {
  if (call.by === "repo") {
    return <>{call.name}</>;
  }
  return (
    <>
      <span className="text-text-muted">{call.by === "you" ? "you" : "zitadel"} · </span>
      {call.name}
    </>
  );
}

function PauseIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 16 16" className="size-3.5" fill="currentColor">
      <rect x="4" y="3" width="2.5" height="10" rx="0.75" />
      <rect x="9.5" y="3" width="2.5" height="10" rx="0.75" />
    </svg>
  );
}

function PlayIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 16 16" className="size-3.5" fill="currentColor">
      <path d="M5 3.4v9.2a.75.75 0 0 0 1.14.64l7.4-4.6a.75.75 0 0 0 0-1.28l-7.4-4.6A.75.75 0 0 0 5 3.4Z" />
    </svg>
  );
}
