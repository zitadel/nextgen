"use client";

import { useState } from "react";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginPreview } from "./showcase/login-preview";
import type { Page } from "./showcase/types";

/**
 * A page of the login before and after a change, live, the frame's Before /
 * After switch between the two, After first: the change made. The visitor
 * walks either flow with its action, and a switch starts it over. `reserve`
 * as LoginPreview's: the tallest screen's height, held while the atoms load.
 * sso-frame.tsx is the same for Acme's single sign-on.
 */
export function BeforeAfterFrame({
  before,
  after,
  reserve,
}: {
  before: Page;
  after: Page;
  reserve: string;
}) {
  const [showAfter, setShowAfter] = useState(true);
  const [screen, setScreen] = useState(0);
  const screens = showAfter ? after.screens : before.screens;
  return (
    <BrowserFrame
      url={after.url}
      showResult={showAfter}
      onToggle={(next) => {
        setShowAfter(next);
        setScreen(0);
      }}
    >
      <LoginPreview
        screens={after.screens}
        before={before.screens}
        showResult={showAfter}
        index={screen}
        onAdvance={() => setScreen((current) => (current + 1) % screens.length)}
        reserve={reserve}
      />
    </BrowserFrame>
  );
}
