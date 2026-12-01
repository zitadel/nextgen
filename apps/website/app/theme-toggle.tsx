"use client";

import {
  type KeyboardEvent as ReactKeyboardEvent,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import { THEME_KEY } from "./theme";
import { SEGMENTS, segment } from "./window";

/** The visitor's choice: a side, or whatever their system shows. */
export type ThemeChoice = "system" | "light" | "dark";

// Told on every choice, so the header's switch and the phone menu's agree.
const CHOICE_EVENT = "zitadel-theme";

function storedChoice(): ThemeChoice {
  try {
    const stored = localStorage.getItem(THEME_KEY);
    return stored === "light" || stored === "dark" ? stored : "system";
  } catch {
    return "system";
  }
}

/**
 * Makes `choice` the page's theme: kept for the next visit, or forgotten for
 * System, which then follows the system as theme.ts's script does.
 */
function setTheme(choice: ThemeChoice) {
  try {
    if (choice === "system") {
      localStorage.removeItem(THEME_KEY);
    } else {
      localStorage.setItem(THEME_KEY, choice);
    }
  } catch {
    // Private mode: the choice lasts until the page reloads.
  }
  const system = matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
  document.documentElement.dataset.theme = choice === "system" ? system : choice;
  window.dispatchEvent(new Event(CHOICE_EVENT));
}

/** Whether the page shows its light side, following every change (theme.ts). */
export function usePageLight(): boolean {
  const [light, setLight] = useState(false);

  useEffect(() => {
    const root = document.documentElement;
    const read = () => setLight(root.dataset.theme === "light");
    read();
    const observer = new MutationObserver(read);
    observer.observe(root, { attributes: true, attributeFilter: ["data-theme"] });
    return () => observer.disconnect();
  }, []);

  return light;
}

/** The visitor's current choice, following the other controls and tabs. */
function useThemeChoice(): ThemeChoice {
  const [choice, setChoice] = useState<ThemeChoice>("system");

  useEffect(() => {
    const read = () => setChoice(storedChoice());
    read();
    window.addEventListener(CHOICE_EVENT, read);
    window.addEventListener("storage", read);
    return () => {
      window.removeEventListener(CHOICE_EVENT, read);
      window.removeEventListener("storage", read);
    };
  }, []);

  return choice;
}

/** A sun for light, a moon for dark, a screen for the system's. */
export function ThemeIcon({ theme }: { theme: ThemeChoice }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.4"
      strokeLinecap="round"
      strokeLinejoin="round"
      className="size-4"
    >
      {theme === "light" && (
        <>
          <circle cx="8" cy="8" r="3" />
          <path d="M8 1.5v1.25M8 13.25v1.25M1.5 8h1.25M13.25 8h1.25M3.4 3.4l.9.9M11.7 11.7l.9.9M3.4 12.6l.9-.9M11.7 4.3l.9-.9" />
        </>
      )}
      {theme === "dark" && <path d="M13.5 9.6A5.75 5.75 0 0 1 6.4 2.5a5.75 5.75 0 1 0 7.1 7.1Z" />}
      {theme === "system" && (
        <>
          <rect x="1.75" y="2.5" width="12.5" height="8.5" rx="1.5" />
          <path d="M5.5 13.75h5M8 11v2.75" />
        </>
      )}
    </svg>
  );
}

const CHOICES: { value: ThemeChoice; label: string }[] = [
  { value: "system", label: "System" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
];

/**
 * The switch between the system's theme and either side, as three buttons:
 * at the foot of the phone menu (the header has ThemeMenu).
 */
export function ThemeSwitch({ className = "" }: { className?: string }) {
  const choice = useThemeChoice();
  return (
    <fieldset className={`${SEGMENTS} ${className}`}>
      <legend className="sr-only">Theme</legend>
      {CHOICES.map(({ value, label }) => (
        <button
          key={value}
          type="button"
          aria-pressed={choice === value}
          aria-label={label}
          title={label}
          onClick={() => setTheme(value)}
          className={`${segment(choice === value)} inline-flex items-center`}
        >
          <ThemeIcon theme={value} />
        </button>
      ))}
    </fieldset>
  );
}

/**
 * The header's theme control: one button showing the current choice's icon,
 * named for it ("Theme: System"), that opens a menu of System, Light and
 * Dark with the current one checked. The menu button pattern: it opens on
 * the checked item, the arrow keys, Home and End move through the items,
 * Enter, Space or a click picks one and closes it, and Escape, Tab or a
 * click outside closes it, Escape giving the button its focus back.
 */
export function ThemeMenu({ className = "" }: { className?: string }) {
  const choice = useThemeChoice();
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const items = useRef<(HTMLButtonElement | null)[]>([]);
  const checked = useRef(0);
  const menu = useId();
  const current = CHOICES.find(({ value }) => value === choice) ?? CHOICES[0];
  checked.current = Math.max(
    0,
    CHOICES.findIndex(({ value }) => value === choice),
  );

  useEffect(() => {
    const element = root.current;
    if (!open || !element) return;
    items.current[checked.current]?.focus();
    const onPointerDown = (event: PointerEvent) => {
      if (event.target instanceof Node && !element.contains(event.target)) setOpen(false);
    };
    const onFocusOut = (event: FocusEvent) => {
      if (event.relatedTarget instanceof Node && !element.contains(event.relatedTarget)) {
        setOpen(false);
      }
    };
    document.addEventListener("pointerdown", onPointerDown);
    element.addEventListener("focusout", onFocusOut);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      element.removeEventListener("focusout", onFocusOut);
    };
  }, [open]);

  const onMenuKey = (event: ReactKeyboardEvent) => {
    const at = items.current.indexOf(document.activeElement as HTMLButtonElement);
    const last = CHOICES.length - 1;
    let to: number | undefined;
    if (event.key === "ArrowDown") to = at >= last ? 0 : at + 1;
    else if (event.key === "ArrowUp") to = at <= 0 ? last : at - 1;
    else if (event.key === "Home") to = 0;
    else if (event.key === "End") to = last;
    if (to !== undefined) {
      event.preventDefault();
      items.current[to]?.focus();
    } else if (event.key === "Escape") {
      event.preventDefault();
      setOpen(false);
      button.current?.focus();
    } else if (event.key === "Tab") {
      setOpen(false);
    }
  };

  const name = `Theme: ${current?.label ?? "System"}`;
  return (
    <div ref={root} className={`relative ${className}`}>
      <button
        ref={button}
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={menu}
        aria-label={name}
        title={name}
        onClick={() => setOpen((shown) => !shown)}
        onKeyDown={(event) => {
          if (event.key === "ArrowDown" || event.key === "ArrowUp") {
            event.preventDefault();
            setOpen(true);
          }
        }}
        className="flex size-9 cursor-pointer items-center justify-center rounded-xl text-text-secondary transition-colors hover:bg-tint/[0.06] hover:text-text-primary aria-expanded:bg-tint/[0.06] aria-expanded:text-text-primary"
      >
        <ThemeIcon theme={choice} />
      </button>
      <div
        id={menu}
        role="menu"
        aria-label="Theme"
        hidden={!open}
        onKeyDown={onMenuKey}
        className="absolute top-full right-0 z-50 mt-3 flex w-36 flex-col rounded-2xl border border-window-border bg-window p-1.5 shadow-(--window-shadow)"
      >
        {CHOICES.map(({ value, label }, index) => (
          <button
            key={value}
            ref={(element) => {
              items.current[index] = element;
            }}
            type="button"
            role="menuitemradio"
            aria-checked={choice === value}
            tabIndex={-1}
            onClick={() => {
              setTheme(value);
              setOpen(false);
              button.current?.focus();
            }}
            className="flex h-9 cursor-pointer items-center gap-2.5 rounded-xl px-2.5 text-left text-sm text-text-secondary outline-none transition-colors hover:bg-tint/[0.05] hover:text-text-primary focus-visible:bg-tint/[0.07] focus-visible:text-text-primary aria-checked:text-text-primary"
          >
            <ThemeIcon theme={value} />
            <span className="flex-1">{label}</span>
            {choice === value && (
              <svg aria-hidden="true" viewBox="0 0 16 16" fill="none" className="size-3.5">
                <path
                  d="M3.5 8.5l3 3 6-7"
                  stroke="currentColor"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
            )}
          </button>
        ))}
      </div>
    </div>
  );
}
