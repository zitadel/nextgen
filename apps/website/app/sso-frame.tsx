"use client";

import { useEffect, useRef, useState } from "react";
import { useStoryPlay } from "./agent-story";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginPreview } from "./showcase/login-preview";
import { prefersReducedMotion, useSeen } from "./showcase/motion";
import { login, loginWithAcmeSso } from "./showcase/sessions";

// Where the frame stands: the login before Acme's single sign-on, After with
// the button the change added ringed, and that button chosen.
type Phase = "before" | "marked" | "busy";

// When each phase of the change plays, in milliseconds after the frame is
// well in view: once, never again on that page.
const PLAY: readonly [Phase, number][] = [
  ["marked", 900],
  ["busy", 2900],
];

// How long the chosen button shows before the frame comes back to rest on
// After, its ring on: a disabled button at rest would read as broken.
const CHOSEN = 1800;

/**
 * The sign-in at setup's login page before and after Acme's single sign-on
 * is connected. It opens on Before, and once it is well in view it plays the
 * change once: After, then "Continue with Acme SSO" chosen, then After
 * again. On After the button keeps a quiet ring in the card's own ink
 * (login-preview.module.css): the site pointing at what changed, not part of
 * the login. What the login draws once the button is chosen is its last
 * screen before the browser leaves for Acme's provider: the same step with
 * the provider buttons disabled while it submits (default.liquid). The login
 * paints no screen of its own for the redirect (zitadel-login.ts,
 * navigatesOnComplete), so neither does this. With reduced motion it shows
 * After, ring on, at once. The Before / After switch, the flow's own action
 * and the button work throughout; any of them stops the play. Inside a story
 * (agent-story.tsx) the story leads: Before while the ask is typed and the
 * commands run, then the change's play on its result, every time it comes
 * round. `reserve` as LoginPreview's.
 */
export function SsoFrame({ reserve }: { reserve: string }) {
  const root = useRef<HTMLDivElement>(null);
  const seen = useSeen(root, { threshold: 0.6 });
  const story = useStoryPlay();
  const [phase, setPhase] = useState<Phase>("before");
  const [screen, setScreen] = useState(0);
  const [stopped, setStopped] = useState(false);

  useEffect(() => {
    if (prefersReducedMotion()) {
      setPhase("marked");
      setStopped(true);
    }
  }, []);

  useEffect(() => {
    if (!seen || stopped || story) {
      return;
    }
    const timers = PLAY.map(([next, at]) => setTimeout(() => setPhase(next), at));
    return () => {
      for (const timer of timers) {
        clearTimeout(timer);
      }
    };
  }, [seen, stopped, story]);

  // In a story: Before until its result, then the change's play.
  useEffect(() => {
    if (!story || stopped) {
      return;
    }
    if (story.phase !== "result") {
      setPhase("before");
      setScreen(0);
      return;
    }
    const timers = PLAY.map(([next, at]) => setTimeout(() => setPhase(next), at));
    return () => {
      for (const timer of timers) {
        clearTimeout(timer);
      }
    };
  }, [story?.phase, stopped]);

  // The chosen button, played or clicked, comes back to rest on After.
  useEffect(() => {
    if (phase !== "busy") {
      return;
    }
    const timer = setTimeout(() => setPhase("marked"), CHOSEN);
    return () => clearTimeout(timer);
  }, [phase]);

  const after = phase !== "before";
  const screens = after ? loginWithAcmeSso.screens : login.screens;

  return (
    <div ref={root} className="h-full">
      <BrowserFrame
        url={login.url}
        showResult={after}
        onToggle={(next) => {
          setStopped(true);
          story?.stop();
          setPhase(next ? "marked" : "before");
          setScreen(0);
        }}
      >
        <LoginPreview
          screens={loginWithAcmeSso.screens}
          before={login.screens}
          showResult={after}
          index={screen}
          onAdvance={() => {
            setStopped(true);
            story?.stop();
            setPhase((current) => (current === "before" ? current : "marked"));
            setScreen((current) => (current + 1) % screens.length);
          }}
          providers={phase === "before" ? undefined : phase}
          onProvider={() => {
            setStopped(true);
            story?.stop();
            setPhase("busy");
          }}
          reserve={reserve}
        />
      </BrowserFrame>
    </div>
  );
}
