"use client";

import { useState } from "react";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginPreview } from "./showcase/login-preview";
import { login, loginWithAcmeSso } from "./showcase/sessions";

/**
 * The sign-in at setup's login page before and after Acme's single sign-on
 * is connected, the frame's Before / After switch between the two, After
 * first: the change made. The visitor walks either flow with its action, and
 * a switch starts it over. `reserve` as LoginPreview's.
 */
export function SsoFrame({ reserve }: { reserve: string }) {
  const [after, setAfter] = useState(true);
  const [screen, setScreen] = useState(0);
  const screens = after ? loginWithAcmeSso.screens : login.screens;
  return (
    <BrowserFrame
      url={login.url}
      showResult={after}
      onToggle={(next) => {
        setAfter(next);
        setScreen(0);
      }}
    >
      <LoginPreview
        screens={loginWithAcmeSso.screens}
        before={login.screens}
        showResult={after}
        index={screen}
        onAdvance={() => setScreen((current) => (current + 1) % screens.length)}
        reserve={reserve}
      />
    </BrowserFrame>
  );
}
