"use client";

import { createContext, type ReactNode, useContext, useEffect, useRef, useState } from "react";
import { prefersReducedMotion, useInView } from "./showcase/motion";

/**
 * Where a front-page story stands: the ask being typed, the commands your
 * agent ran ticking in, or the result the picture shows.
 */
export type StoryPhase = "ask" | "work" | "result";

type StoryPlay = {
  phase: StoryPhase;
  /** How much of the ask is typed, how many commands show, how many are done. */
  typed: number;
  shown: number;
  done: number;
  stop: () => void;
};

const StoryPlayContext = createContext<StoryPlay | null>(null);

/**
 * The story a picture or a strip plays in, if any: where it stands, and
 * `stop` for the picture to end the loop when the visitor takes over. Null
 * outside a story, where a picture plays on its own.
 */
export function useStoryPlay(): StoryPlay | null {
  return useContext(StoryPlayContext);
}

// The pace: a character of the ask, a command showing and then done, the
// pauses between, in milliseconds.
const TYPE = 28;
const AFTER_ASK = 350;
const RUNNING = 700;
const BETWEEN = 200;
const AFTER_WORK = 350;

/**
 * A story told as it happens (stories.tsx), around its whole row: the ask
 * typed out in its strip (AgentStrip), each command your agent ran
 * (showcase/runs.ts) ticking in as it finishes, then the picture playing what
 * came of it (`useStoryPlay`); it holds for `hold` and starts over. It plays
 * only while well in view and holds while the pointer or focus is on the row;
 * the picture's own controls stop it on the result. With `once`, as a
 * feature page leads with it, it plays through one time as soon as part of
 * it is in view, whatever the pointer rests on, and stays on its result. The
 * server renders it whole, ask typed and every command done, for crawlers
 * and without script; with reduced motion it stays so. `ask` is the ask's
 * text and `count` the number of commands, as the strip shows them.
 */
export function AgentStory({
  ask,
  count,
  hold,
  once = false,
  children,
}: {
  ask: string;
  count: number;
  hold: number;
  once?: boolean;
  children: ReactNode;
}) {
  const root = useRef<HTMLDivElement>(null);
  const inView = useInView(root, once ? 0.2 : 0.5);
  const [phase, setPhase] = useState<StoryPhase>("result");
  const [typed, setTyped] = useState(ask.length);
  const [shown, setShown] = useState(count);
  const [done, setDone] = useState(count);
  const [stopped, setStopped] = useState(false);
  const [held, setHeld] = useState(false);

  const restart = () => {
    setTyped(0);
    setShown(0);
    setDone(0);
    setPhase("ask");
  };

  const stop = () => {
    setStopped(true);
    setTyped(ask.length);
    setShown(count);
    setDone(count);
    setPhase("result");
  };

  // With motion, the story starts from the ask before anyone sees it.
  useEffect(() => {
    if (prefersReducedMotion()) {
      setStopped(true);
    } else {
      setTyped(0);
      setShown(0);
      setDone(0);
      setPhase("ask");
    }
  }, []);

  // Held while the pointer or focus is on the row. Listened to here, not as
  // props, since the wrapper is no control of its own.
  useEffect(() => {
    const element = root.current;
    if (!element) {
      return;
    }
    const holdOn = () => setHeld(true);
    const release = () => setHeld(false);
    const blur = (event: FocusEvent) => {
      if (!element.contains(event.relatedTarget as Node | null)) {
        setHeld(false);
      }
    };
    element.addEventListener("pointerenter", holdOn);
    element.addEventListener("pointerleave", release);
    element.addEventListener("focusin", holdOn);
    element.addEventListener("focusout", blur);
    return () => {
      element.removeEventListener("pointerenter", holdOn);
      element.removeEventListener("pointerleave", release);
      element.removeEventListener("focusin", holdOn);
      element.removeEventListener("focusout", blur);
    };
  }, []);

  const playing = inView && !stopped && (once || !held);

  // One step at a time, so a pause holds it where it is.
  useEffect(() => {
    if (!playing || (once && phase === "result")) {
      return;
    }
    let next: [number, () => void];
    if (phase === "ask") {
      next =
        typed < ask.length
          ? [TYPE, () => setTyped(typed + 1)]
          : [AFTER_ASK, () => setPhase("work")];
    } else if (phase === "work") {
      if (done < shown) {
        next = [RUNNING, () => setDone(done + 1)];
      } else if (shown < count) {
        next = [shown === 0 ? 0 : BETWEEN, () => setShown(shown + 1)];
      } else {
        next = [AFTER_WORK, () => setPhase("result")];
      }
    } else {
      next = [hold, restart];
    }
    const [wait, step] = next;
    const timer = setTimeout(step, wait);
    return () => clearTimeout(timer);
  }, [playing, once, phase, typed, shown, done, ask.length, count, hold]);

  return (
    <StoryPlayContext.Provider value={{ phase, typed, shown, done, stop }}>
      <div ref={root}>{children}</div>
    </StoryPlayContext.Provider>
  );
}

/**
 * The story's strip, in its words' column under the heading: your ask, typed
 * as the story plays, and under it each command your agent ran, ticking in
 * with a check once it finishes. The ask's rest and the commands still to
 * come are in the page but invisible, so the strip holds its height. Whole
 * outside a story.
 */
export function AgentStrip({ ask, commands }: { ask: string; commands: readonly ReactNode[] }) {
  const story = useStoryPlay();
  const typed = story?.typed ?? ask.length;
  const shown = story?.shown ?? commands.length;
  const done = story?.done ?? commands.length;
  return (
    <div className="rounded-xl border border-window-border bg-window px-4 py-3">
      <p className="flex gap-3 font-mono text-[0.8125rem] text-text-primary leading-6">
        <span aria-hidden="true" className="w-[1ch] shrink-0 select-none text-text-accent">
          &gt;
        </span>
        <span className="min-w-0">
          <span className="sr-only">You: {ask}</span>
          <span aria-hidden="true">
            {ask.slice(0, typed)}
            <span className="opacity-0">{ask.slice(typed)}</span>
          </span>
        </span>
      </p>
      <ol aria-label="What your agent ran" className="mt-1.5 flex flex-col gap-1">
        {commands.map((command, index) => (
          <li
            // biome-ignore lint/suspicious/noArrayIndexKey: a story's fixed commands
            key={index}
            className={`flex gap-3 font-mono text-[0.6875rem] text-text-secondary leading-5 transition-opacity duration-300 motion-reduce:transition-none sm:text-xs ${
              index < shown ? "opacity-100" : "opacity-0"
            }`}
          >
            <span aria-hidden="true" className="w-[1ch] shrink-0 select-none text-text-muted">
              {index < done ? "✓" : "·"}
            </span>
            <span className="min-w-0 pl-[2ch] -indent-[2ch]">
              <span aria-hidden="true" className="select-none text-text-muted">
                ${" "}
              </span>
              {command}
            </span>
          </li>
        ))}
      </ol>
    </div>
  );
}

/**
 * A picture with no play of its own, such as a window of events: its list
 * items fade in once the story reaches the result, one after another, and
 * the window around them stays, so it holds its place. Always shown outside
 * a story.
 */
export function ShownOnResult({ children }: { children: ReactNode }) {
  const story = useStoryPlay();
  const shown = !story || story.phase === "result";
  return (
    <div
      className={`[&_li]:transition-opacity [&_li]:duration-500 motion-reduce:[&_li]:transition-none [&_li:nth-child(2)]:delay-100 [&_li:nth-child(3)]:delay-200 [&_li:nth-child(4)]:delay-300 [&_li:nth-child(5)]:delay-[400ms] ${
        shown ? "" : "[&_li]:opacity-0 [&_li]:delay-0"
      }`}
    >
      {children}
    </div>
  );
}
