"use client";

import { useEffect, useRef, useState } from "react";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginPreview, type ProviderState } from "./showcase/login-preview";
import { prefersReducedMotion, useSeen } from "./showcase/motion";
import { login, loginWithAcmeSso } from "./showcase/sessions";

// Where the frame stands: the login before Acme's single sign-on, the button
// the change added (ringed for a moment, then plain), and that button chosen.
type Phase = "before" | "marked" | "after" | "busy";

// When each phase of the change plays, in milliseconds after the frame is
// well in view: once, never again on that page. It comes to rest on After,
// the button enabled, as reduced motion shows it: a disabled button at rest
// would read as broken.
const PLAY: readonly [Phase, number][] = [
  ["marked", 900],
  ["busy", 2900],
  ["after", 4700],
];

/**
 * The sign-in at setup's login page before and after Acme's single sign-on
 * is connected. It opens on Before, and once it is well in view it plays the
 * change once: After, with "Continue with Acme SSO" ringed for a moment, then
 * that button chosen, then After again. What the login draws once the button
 * is chosen is its last screen before the browser leaves for Acme's
 * provider: the same step with the provider buttons disabled while it
 * submits (default.liquid). The login paints no screen of its own for the
 * redirect (zitadel-login.ts, navigatesOnComplete), so neither does this.
 * With reduced motion it shows After at once, and choosing the button shows
 * the same last screen. The Before / After switch and the flow's own action work
 * throughout; a switch stops the play. `reserve` as LoginPreview's.
 */
export function SsoFrame({ reserve }: { reserve: string }) {
  const root = useRef<HTMLDivElement>(null);
  const seen = useSeen(root, { threshold: 0.6 });
  const [phase, setPhase] = useState<Phase>("before");
  const [screen, setScreen] = useState(0);
  const [stopped, setStopped] = useState(false);

  useEffect(() => {
    if (prefersReducedMotion()) {
      setPhase("after");
      setStopped(true);
    }
  }, []);

  useEffect(() => {
    if (!seen || stopped) {
      return;
    }
    const timers = PLAY.map(([next, at]) => setTimeout(() => setPhase(next), at));
    return () => {
      for (const timer of timers) {
        clearTimeout(timer);
      }
    };
  }, [seen, stopped]);

  const after = phase !== "before";
  const screens = after ? loginWithAcmeSso.screens : login.screens;
  const providers: ProviderState | undefined =
    phase === "marked" || phase === "busy" ? phase : undefined;

  return (
    <div ref={root} className="h-full">
      <BrowserFrame
        url={login.url}
        showResult={after}
        onToggle={(next) => {
          setStopped(true);
          setPhase(next ? "after" : "before");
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
            setPhase((current) => (current === "before" ? current : "after"));
            setScreen((current) => (current + 1) % screens.length);
          }}
          providers={providers}
          onProvider={() => {
            setStopped(true);
            setPhase("busy");
          }}
          reserve={reserve}
        />
      </BrowserFrame>
    </div>
  );
}
