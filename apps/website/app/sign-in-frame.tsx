"use client";

import { useEffect, useRef, useState } from "react";
import { useStoryPlay } from "./agent-story";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginPreview } from "./showcase/login-preview";
import { prefersReducedMotion, useInView } from "./showcase/motion";
import { login } from "./showcase/sessions";

// The default login flow's screens as the step indicator names them.
const STEPS = ["Email", "Password", "Signed in"] as const;

// How long each screen stays before the next, in milliseconds: the email and
// the password long enough to read, signed in long enough to land before the
// loop starts over at the email.
const DWELL = [1200, 1400, 3200] as const;

/**
 * The login setup serves, walking itself from the sign-in to "You're signed
 * in" and starting over, for as long as it is well in view: the email, the
 * password, then signed in, each a screen of the default flow
 * (showcase/sessions.ts). It holds while the pointer or focus is on it. A
 * step indicator in the title bar says where it is and takes the visitor to
 * any step; that, or the flow's own action, stops the loop for good. With
 * reduced motion it shows signed in at once and never moves. Inside a story
 * (agent-story.tsx) the story leads instead: the email while the ask is typed
 * and the commands run, then the walk to signed in once, held there.
 */
export function SignInFrame() {
  const root = useRef<HTMLDivElement>(null);
  const inView = useInView(root, 0.6);
  const story = useStoryPlay();
  const [index, setIndex] = useState(0);
  const [stopped, setStopped] = useState(false);
  const [held, setHeld] = useState(false);

  useEffect(() => {
    if (prefersReducedMotion()) {
      setIndex(login.screens.length - 1);
      setStopped(true);
    }
  }, []);

  // Held while the pointer or focus is on the frame. Listened to here, not
  // as props, since the frame's wrapper is no control of its own.
  useEffect(() => {
    const element = root.current;
    if (!element) {
      return;
    }
    const hold = () => setHeld(true);
    const release = () => setHeld(false);
    const blur = (event: FocusEvent) => {
      if (!element.contains(event.relatedTarget as Node | null)) {
        setHeld(false);
      }
    };
    element.addEventListener("pointerenter", hold);
    element.addEventListener("pointerleave", release);
    element.addEventListener("focusin", hold);
    element.addEventListener("focusout", blur);
    return () => {
      element.removeEventListener("pointerenter", hold);
      element.removeEventListener("pointerleave", release);
      element.removeEventListener("focusin", hold);
      element.removeEventListener("focusout", blur);
    };
  }, []);

  const playing = !story && inView && !stopped && !held;

  // In a story: the email until its result, then signed in by way of the
  // password, as on its own.
  useEffect(() => {
    if (!story || stopped) {
      return;
    }
    if (story.phase !== "result") {
      setIndex(0);
      return;
    }
    const timers = [
      setTimeout(() => setIndex(1), DWELL[0]),
      setTimeout(() => setIndex(2), DWELL[0] + DWELL[1]),
    ];
    return () => {
      for (const timer of timers) {
        clearTimeout(timer);
      }
    };
  }, [story?.phase, stopped]);

  useEffect(() => {
    if (!playing) {
      return;
    }
    const timer = setTimeout(
      () => setIndex((index + 1) % login.screens.length),
      DWELL[index] ?? DWELL[0],
    );
    return () => clearTimeout(timer);
  }, [playing, index]);

  const go = (next: number) => {
    setStopped(true);
    story?.stop();
    setIndex(next);
  };

  return (
    <div ref={root} className="h-full">
      <BrowserFrame
        url={login.url}
        showResult
        control={
          <ol aria-label="Steps of the sign-in" className="flex items-center">
            {STEPS.map((label, step) => (
              <li key={label}>
                <button
                  type="button"
                  aria-label={label}
                  aria-current={step === index ? "step" : undefined}
                  onClick={() => go(step)}
                  className="group flex size-6 cursor-pointer items-center justify-center rounded-md"
                >
                  <span
                    className={`block size-1.5 rounded-full transition-colors ${
                      step === index ? "bg-text-primary" : "bg-tint/25 group-hover:bg-tint/50"
                    }`}
                  />
                </button>
              </li>
            ))}
          </ol>
        }
      >
        <LoginPreview
          screens={login.screens}
          index={index}
          onAdvance={() => go((index + 1) % login.screens.length)}
        />
      </BrowserFrame>
    </div>
  );
}
