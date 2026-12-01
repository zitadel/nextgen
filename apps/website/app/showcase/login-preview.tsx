"use client";

import { type CSSProperties, type ReactNode, useEffect, useId, useRef, useState } from "react";
import { Logo } from "../logo";
import {
  type BrandChoice,
  baseProperties,
  lightProperties,
  paintedProperties,
} from "./brand-tokens";
import styles from "./login-preview.module.css";
import { usePageLight } from "../theme-toggle";
import { useSeen } from "./motion";
import type { Screen } from "./types";

// How far below the viewport a preview may still be when the atoms start
// loading, so they are there by the time it scrolls in.
const LOAD_MARGIN = "600px";

type Layers = { dark: Record<string, string>; light: Record<string, string> };

// One load for every preview on the page: the first import defines the custom
// elements, the second holds the design system's defaults, both sides.
let atoms: Promise<Layers> | undefined;
function loadAtoms() {
  atoms ??= Promise.all([
    import("@zitadel/components/atoms"),
    import("@zitadel/components/tokens"),
  ]).then(([, { tokens, cssVars, tokensCss, THEME_SELECTORS }]) => ({
    dark: baseProperties(tokens, cssVars),
    light: lightProperties(tokensCss, THEME_SELECTORS.light),
  }));
  return atoms;
}

// The provider buttons' label, `sso.continue_with` of the template's English
// copy (packages/components/src/orchestrator/locales/en.ts).
const CONTINUE_WITH = "Continue with {name}";

/**
 * How the shown screen's provider buttons stand: `marked`, ringed as the
 * change that added them; `busy`, disabled as default.liquid
 * passes them while the step submits the chosen provider, the last thing the
 * login draws before the browser leaves for it.
 */
export type ProviderState = "marked" | "busy";

/**
 * A step of the login as the default template renders it, in its English copy
 * (packages/components/src/orchestrator): the header, the fields, the action,
 * the identity providers right under it with no rule between (default.liquid
 * passes the atom no divider), a secondary action under them, such as the
 * passkey's, and the line under them all. The action calls `onAction`.
 */
function Card({
  screen,
  onAction,
  providers,
  onProvider,
  design = "centered",
}: {
  screen: Screen;
  onAction?: () => void;
  providers?: ProviderState;
  onProvider?: () => void;
  design?: Design;
}) {
  const onSecondary = screen.advanceOn === "secondary" ? onAction : undefined;
  const onPrimary = screen.advanceOn === "secondary" ? undefined : onAction;
  const body = (
    <>
      {screen.fields.length > 0 && (
        <div className="zl-field-group">
          {screen.fields.map((field) => (
            <zl-field
              key={field.label}
              label={field.label}
              type={field.type ?? "text"}
              placeholder={field.placeholder}
              autocomplete="off"
              required={field.required}
              data-marked={field.marked || undefined}
            />
          ))}
        </div>
      )}
      <div className="zl-card-actions">
        {screen.action && (
          <zl-button
            hierarchy="primary"
            size="medium"
            type="button"
            label={screen.action}
            block
            onClick={onPrimary}
          />
        )}
        {screen.providers && (
          <zl-sso-providers
            providers={screen.providers}
            label-format={CONTINUE_WITH}
            disabled={providers === "busy" || undefined}
            data-marked={providers === "marked" || undefined}
            onClick={onProvider}
          />
        )}
        {screen.secondary && (
          <zl-button
            hierarchy="secondary"
            size="medium"
            type="button"
            label={screen.secondary}
            block
            onClick={onSecondary}
          />
        )}
        {screen.nav && (
          <p className="zl-card-nav">
            {screen.nav.lead}
            <button type="button" className="zl-card-nav__link">
              {screen.nav.link}
            </button>
          </p>
        )}
      </div>
    </>
  );
  // The minimal design (packages/config/defaults/branding/minimal/login.liquid):
  // the title and the fields straight on the page, no card and no line
  // under the title.
  if (design === "minimal") {
    return (
      <section className={styles.minimal}>
        <h3 className="zl-card-title">{screen.title}</h3>
        {body}
      </section>
    );
  }
  return (
    <zl-card>
      <h3 slot="header" className="zl-card-title">
        {screen.title}
      </h3>
      {screen.subtitle && (
        <p slot="header" className="zl-card-subtitle">
          {screen.subtitle}
        </p>
      )}
      {body}
    </zl-card>
  );
}

/** Which shipped design draws the steps: the built-in one, which `centered` copies, or `minimal`. */
export type Design = "centered" | "minimal";

/**
 * A page of the login, built from the atoms of @zitadel/components, the
 * product's own UI code, so it is as sharp as the page around it and never
 * older than the login it shows. It shows `screens[index]`, and its action
 * calls `onAdvance`, so the visitor walks the flow. Every screen, with
 * `before`'s, stacks in one place and only the shown one is visible: the
 * frame keeps the tallest one's height, so nothing below it moves while the
 * visitor switches or walks. `showResult` picks `screens` over `before`.
 * `choice` sets the --zl-* properties the visitor picked in Embedded login's
 * brand frame (brand-frame.tsx); without one, the design system's own look.
 * Its light side follows the page's (theme.ts). The
 * atoms load once the first preview nears the viewport; until then, and if
 * they cannot load, it says so instead, at `reserve`'s height when given (a
 * CSS length, the tallest screen's), so nothing around it moves when they
 * arrive. Nothing submits: there is no server behind it.
 */
export function LoginPreview({
  screens,
  before,
  showResult = true,
  index = 0,
  onAdvance,
  choice,
  reserve,
  providers,
  onProvider,
  design,
  logo,
  bare = false,
}: {
  screens: Screen[];
  before?: Screen[];
  showResult?: boolean;
  index?: number;
  onAdvance?: () => void;
  choice?: BrandChoice;
  reserve?: string;
  /** How the shown screen's provider buttons stand, and what choosing one does. */
  providers?: ProviderState;
  onProvider?: () => void;
  /** The shipped design that draws the steps; the built-in one when unset. */
  design?: Design;
  /** A mark over the card, as a design shows branding.json's `logo_url`. */
  logo?: ReactNode;
  /** The card alone on the page's own ground, with no ground or room of its own around it. */
  bare?: boolean;
}) {
  const [layers, setLayers] = useState<Layers>();
  const [failed, setFailed] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  // Keeps the SVG ids of each trustmark's logo apart (logo.tsx).
  const logoId = `preview-${useId().replace(/[^\w-]/g, "")}`;

  const near = useSeen(root, { rootMargin: LOAD_MARGIN });
  const pageLight = usePageLight();
  const stack = useRef<HTMLDivElement>(null);
  // The visitor pressed the shown screen's action, which hides that screen.
  const advanced = useRef(false);

  useEffect(() => {
    if (!near) {
      return;
    }
    let canceled = false;
    loadAtoms().then(
      (loaded) => {
        if (!canceled) {
          setLayers(loaded);
        }
      },
      () => {
        if (!canceled) {
          setFailed(true);
        }
      },
    );
    return () => {
      canceled = true;
    };
  }, [near]);

  const advance = () => {
    advanced.current = true;
    onAdvance?.();
  };

  // The pressed action's screen goes inert, which would drop the focus: it
  // moves on to the next screen's first field, or its action. Only the
  // preview's own action moves it, never Before / After or a theme.
  useEffect(() => {
    if (!advanced.current) {
      return;
    }
    advanced.current = false;
    stack.current
      ?.querySelector('[data-shown="true"]')
      ?.querySelector<HTMLElement>("zl-field, zl-button")
      ?.focus();
  }, [index]);

  const style = {
    ...(reserve && { minHeight: reserve }),
    ...(layers && {
      ...layers.dark,
      ...(pageLight && layers.light),
      ...(choice && paintedProperties(choice)),
    }),
  } as CSSProperties;
  const flows = [
    ...(before ? [{ screens: before, current: !showResult }] : []),
    { screens, current: showResult },
  ];

  return (
    <div ref={root} className={`${styles.preview} ${bare ? styles.bare : ""}`} style={style}>
      {layers ? (
        <div ref={stack} className={styles.stack}>
          {flows.flatMap((flow, flowIndex) =>
            flow.screens.map((screen, screenIndex) => {
              const shown = flow.current && screenIndex === index;
              return (
                <div
                  // biome-ignore lint/suspicious/noArrayIndexKey: fixed flows of fixed screens, never reordered
                  key={`${flowIndex}-${screenIndex}`}
                  className={styles.layer}
                  data-shown={shown}
                  aria-hidden={!shown || undefined}
                  inert={!shown || undefined}
                >
                  {logo && <div className={styles.logo}>{logo}</div>}
                  <Card
                    screen={screen}
                    onAction={shown ? advance : undefined}
                    providers={shown ? providers : undefined}
                    onProvider={shown ? onProvider : undefined}
                    design={design}
                  />
                  <p className={styles.trustmark}>
                    Secured with <Logo id={`${logoId}-${flowIndex}-${screenIndex}`} />
                  </p>
                </div>
              );
            }),
          )}
        </div>
      ) : (
        <p className={styles.status} role="status">
          {failed ? "The components could not be loaded." : "Loading the components…"}
        </p>
      )}
    </div>
  );
}

/**
 * A page of the login on its own, the visitor walking its flow: each action
 * shows the next screen, and the last one's the first again.
 */
export function LoginFlow({ screens }: { screens: Screen[] }) {
  const [index, setIndex] = useState(0);
  return (
    <LoginPreview
      screens={screens}
      index={index}
      onAdvance={() => setIndex((current) => (current + 1) % screens.length)}
    />
  );
}
