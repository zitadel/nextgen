"use client";

import { useEffect, useState } from "react";
import type { Tab } from "./analytics";

// How the visitor wants to see the work: as the ask to their agent, or as
// the command it runs in their terminal. One choice for the page: the start
// window's tabs (start-tabs.tsx) and every story's Prompt / CLI switch
// (ask-or-command.tsx) follow it, and it is kept for the next visit.
const KEY = "start-mode";
const EVENT = "zitadel-start-mode";

function stored(): Tab {
  try {
    return localStorage.getItem(KEY) === "in_terminal" ? "in_terminal" : "with_agent";
  } catch {
    return "with_agent";
  }
}

/** Makes `mode` the page's choice, and tells every switch on it. */
export function setStartMode(mode: Tab) {
  try {
    localStorage.setItem(KEY, mode);
  } catch {
    // Private mode: the choice lasts until the page reloads.
  }
  window.dispatchEvent(new Event(EVENT));
}

/** The page's choice, your agent's until the visitor picks the terminal. */
export function useStartMode(): Tab {
  const [mode, setMode] = useState<Tab>("with_agent");

  useEffect(() => {
    const read = () => setMode(stored());
    read();
    window.addEventListener(EVENT, read);
    window.addEventListener("storage", read);
    return () => {
      window.removeEventListener(EVENT, read);
      window.removeEventListener("storage", read);
    };
  }, []);

  return mode;
}
