"use client";

import { useEffect, useRef, useState } from "react";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginPreview } from "./showcase/login-preview";
import { prefersReducedMotion, useSeen } from "./showcase/motion";
import { login } from "./showcase/sessions";

// The default login flow's screens as the step indicator names them.
const STEPS = ["Email", "Password", "Signed in"] as const;

// When each next screen shows, in milliseconds after the frame is well in
// view: once, never again on that page.
const PLAY = [1200, 2600] as const;

/**
 * The login setup serves, walking itself from the sign-in to "You're signed
 * in" once it is well in view: the email, the password, then signed in,
 * each a screen of the default flow (showcase/sessions.ts). A step indicator
 * in the title bar says where it is and takes the visitor to any step; the
 * flow's own action walks it too, and either stops the play. With reduced
 * motion it shows signed in at once.
 */
export function SignInFrame() {
  const root = useRef<HTMLDivElement>(null);
  const seen = useSeen(root, { threshold: 0.6 });
  const [index, setIndex] = useState(0);
  const [stopped, setStopped] = useState(false);

  useEffect(() => {
    if (prefersReducedMotion()) {
      setIndex(login.screens.length - 1);
      setStopped(true);
    }
  }, []);

  useEffect(() => {
    if (!seen || stopped) {
      return;
    }
    const timers = PLAY.map((at, step) => setTimeout(() => setIndex(step + 1), at));
    return () => {
      for (const timer of timers) {
        clearTimeout(timer);
      }
    };
  }, [seen, stopped]);

  const go = (next: number) => {
    setStopped(true);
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
