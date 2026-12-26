import { type LoginPreviewState, type LoginStep, loginPreviewStatesFor } from "@zitadel/components";
import { ZitadelLogin, type ZitadelProject } from "@zitadel/sdk-react";
import { useEffect, useMemo, useRef } from "react";

import type { Ground } from "./preview-stage";

import { apiBase } from "@/api/zitadel";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import { getPlatformProjectId } from "@/runtime/runtime";

export type PreviewJourney = "register" | "login";

export type PreviewState = LoginPreviewState;

type Props = {
  /** Which screen the preview opens. */
  journey: PreviewJourney;
  /** Which side to show, or `revision` to let the branding's own `theme.mode` decide. */
  theme: "light" | "dark" | "revision";
  /** The state the element shows the step in. */
  state: PreviewState;
  /** Told which states show the served step differently from `default`, once it arrives. */
  onStates?: (states: PreviewState[]) => void;
};

/**
 * The real `<zitadel-login>`, against the real sign-in of the selected project.
 *
 * A stubbed step would drift from what the project's settings actually ask
 * for, which is the thing a customer is checking their branding against.
 * The answer carries the revision in use, so the element paints it the
 * way it does for a visitor; nothing here is passed in beside it. The
 * element's preview mode then shows that step in the chosen state and never
 * submits, so the screen writes nothing to the project but the sign-in it
 * opened, which ends by itself.
 *
 * The handle names the selected project and carries no publishable key: the
 * console only discovers its sign-in project's key (Console ADR 0004 §3), and
 * the sign-in calls take the project id alone. The session cookie rides along
 * as on every other console request.
 *
 * The sign-in opens from the console's origin, which a project's origins do not
 * list: the server admits its own origin to open any project's sign-in, though
 * not to go on with it (root ADR 036, amendment of 2026-10-23).
 *
 * Typography is the one thing a visitor sees that this does not: the element
 * mounts as a `widget`, and a widget never injects a font stylesheet into the
 * document that embeds it (the host owns its fonts and its CSP).
 */
export function LoginPreview({
  journey,
  theme,
  state,
  onStates,
  onGround,
}: Props & { onGround?: (ground: Ground) => void }) {
  const root = useRef<HTMLDivElement>(null);
  const read = useRef<() => void>(() => undefined);
  read.current = () => {
    const element = root.current?.querySelector("zitadel-login");
    if (!element || !onGround) return;
    const style = getComputedStyle(element);
    const background = style.getPropertyValue("--zl-background").trim();
    const foreground = style.getPropertyValue("--zl-foreground").trim();
    if (background && foreground) onGround({ background, foreground });
  };
  // A new element on a new key, and its side or style on the one there.
  useEffect(() => {
    const container = root.current;
    if (!container) return;
    const observer = new MutationObserver(() => read.current());
    observer.observe(container, {
      subtree: true,
      childList: true,
      attributes: true,
      attributeFilter: ["data-theme", "style", "theme"],
    });
    read.current();
    return () => observer.disconnect();
  }, []);

  const projectId = useRequiredProjectScope();
  // Stable per project: a fresh object every render would re-set the element
  // property and miss the SDK's per-handle client cache. The platform's sign-in
  // is its own, under `/platform` (ADR 101), which `platform` tells the element.
  const project = useMemo<ZitadelProject>(
    () =>
      Object.freeze({
        projectId,
        proxyPath: apiBase,
        platform: projectId === getPlatformProjectId(),
      }),
    [projectId],
  );

  return (
    <div ref={root} className="contents">
      <ZitadelLogin
        // The element opens its sign-in once, when it mounts, so a different
        // project or journey is a new element. Theme and state are plain
        // props: a switch repaints the one already there.
        key={`${projectId}:${journey}`}
        project={project}
        variant="widget"
        purpose={journey}
        // Unset lets `branding.theme.mode` govern; the element's own `auto`
        // would override the revision's mode with the OS preference.
        theme={theme === "revision" ? undefined : theme}
        previewState={state}
        onLoginStep={({ step }) => {
          // The SDK promises only the few fields of its own step type. The console is first-party
          // and the preview helper reads the whole step, so it names the login's own type.
          onStates?.(loginPreviewStatesFor(step as LoginStep));
          // The step carries the revision; its colours are on the element now.
          read.current();
        }}
      />
    </div>
  );
}
