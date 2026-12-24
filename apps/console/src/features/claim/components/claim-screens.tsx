import { ZitadelLogin } from "@zitadel/sdk-react";
import { Loader2 } from "lucide-react";
import { type ReactNode, useCallback, useEffect, useRef, useState } from "react";
import { ClaimOutcomeCard } from "@/features/claim/components/claim-outcome";
import { NoProjectYet, STANDALONE_BODY, StandaloneScreen } from "@/components/standalone-screen";
import { Badge } from "@/components/ui/badge";
import { useConsoleProject } from "@/features/sign-in/use-console-project";
import { withBasePath } from "@/lib/base-path";
import { type ClaimOutcome, type ClaimWindow, spendClaim } from "@/features/claim/api";
import { clearSessionCaches } from "@/lib/session-cache";
import { formatDateTime } from "@/lib/date";
import {
  hasCells,
  platformRegion,
  projectRegion,
  type Residency,
} from "@/features/residencies/model";
import { useTheme } from "@/theme";

/** The login screen's centred column, reused for every state. */
export function ClaimShell({ children }: { children: ReactNode }) {
  return <StandaloneScreen heading="Claim your project">{children}</StandaloneScreen>;
}

/**
 * The claim window, as the badge the design draws beside the trustmark
 * ("Blocks / signup", `Badge` variant `secondary`).
 *
 * It is about the *project*, not the link in the address bar: an unclaimed
 * project can be claimed for 14 days after it is created (ADR 046), while the
 * link itself lapses in minutes. Both can therefore be true at once — an
 * expired link with eleven days still on the window — so it renders beside a
 * failed outcome rather than instead of one. A claimed project is the
 * exception: nothing is left to count down, and `CompleteClaim` drops it.
 *
 * Days, not a ticking clock: the window is two weeks long, so a
 * second-by-second timer would be motion that never tells the reader anything.
 * `expired` is the server's verdict; the day count is only ever derived for
 * display, and "today" is the skew case — a deadline already past that the
 * server still calls open.
 */
function ClaimWindowBadge({ window, slot }: { window: ClaimWindow; slot?: string }) {
  const days = daysUntil(window.expiresAt);
  return (
    <Badge variant="secondary" slot={slot}>
      {window.expired
        ? "Claim window expired"
        : days === 0
          ? "Expires today"
          : `Expires in ${days} ${days === 1 ? "day" : "days"}`}
    </Badge>
  );
}

/**
 * Whole days from now until `at`, rounded up so a deadline later today reads
 * as a day left rather than as zero-and-expired, and floored at 0 — the server
 * owns the expired verdict, and a clock a few minutes fast must not produce a
 * negative count next to a window it still calls open.
 */
function daysUntil(at: Date): number {
  const ms = at.getTime() - Date.now();
  return Math.max(0, Math.ceil(ms / (24 * 60 * 60 * 1000)));
}

/**
 * What a deployment with cells says about the project being claimed (root
 * ADR 103 §11, ADR 046's 2026-12-16 amendment): its region, the cell its id
 * names, what the claim has the platform keep when that is another region,
 * and that the cell deletes it once the claim window closes. Without
 * cells (`features/residencies/model.ts`) nothing is deleted and every
 * project is where the server runs, so it says nothing. The deletion goes
 * once the project is claimed (`settled`), or when the window is unknown or
 * already closed.
 */
function ClaimFacts({
  projectId,
  residencies,
  window,
  settled = false,
}: {
  projectId: string;
  residencies: readonly Residency[];
  window?: ClaimWindow;
  settled?: boolean;
}) {
  if (!hasCells(residencies)) return null;
  const region = projectRegion(projectId, residencies);
  const platform = platformRegion(residencies);
  const deletes = window && !window.expired && !settled;
  if (!region && !deletes) return null;
  return (
    <p className={`${STANDALONE_BODY} max-w-md text-center text-pretty`}>
      {region && <>Its users and their data are kept in {region}.</>}
      {region && platform && platform !== region && (
        <>
          {" "}
          {settled ? "The" : "Once it is claimed, the"} platform region, {platform}, also keeps its
          name, origins, members and invitations.
        </>
      )}
      {region && deletes && " "}
      {deletes && (
        <>
          Unless it is claimed, the project and its data are deleted on{" "}
          {formatDateTime(window.expiresAt.toISOString())}.
        </>
      )}
    </p>
  );
}

/**
 * The sign-in/registration leg: the embedded widget against the platform
 * project, exactly as `login.tsx` builds it (per-element project handle —
 * see that file for why attributes would lose to the app-wide
 * `configureZitadel()`).
 *
 * `purpose="register"`, not `"login"`: a developer arriving from `zitadel
 * claim` in their terminal has, in the normal case, no account on this
 * deployment yet, so the sign-in step is a dead end they have to notice a
 * link to escape. The default flow's `register` purpose enters at the
 * `register` step (`packages/config/defaults/default-login.json`), whose
 * `sign_in` action navigates back to `identifier` for the returning
 * developer — so the rarer case costs one click and the common case costs
 * none. A claim-specific flow would attach here via the widget's flow key
 * once one exists.
 */
export function ClaimLogin({
  challengeId,
  projectId,
  window,
  residencies,
}: {
  challengeId: string;
  projectId: string;
  window?: ClaimWindow;
  /** The deployment's cells, none without (`ClaimFacts`). */
  residencies: readonly Residency[];
}) {
  const { resolved: theme } = useTheme();
  const params = new URLSearchParams({ challenge_id: challengeId, project_id: projectId });
  const postSignInUrl = withBasePath(`/claim?${params.toString()}`);
  const project = useConsoleProject();

  if (!project) {
    return (
      <NoProjectYet>
        This deployment has nothing to sign in to yet, so the claim cannot start. Finish the setup
        in your terminal, then reopen the claim link.
      </NoProjectYet>
    );
  }

  return (
    <div className="flex flex-col items-center gap-4">
      <p className={STANDALONE_BODY}>Create an account or sign in to claim your project.</p>
      <ClaimFacts projectId={projectId} residencies={residencies} window={window} />
      <ZitadelLogin
        project={project}
        purpose="register"
        theme={theme}
        postSignInUrl={postSignInUrl}
      >
        {/*
          Light-DOM content projected into the widget's shadow trustmark row,
          which is what puts the badge on that row and keeps it styled by the
          console rather than by the widget. `slot` goes on the badge itself,
          not a wrapper: a wrapping span is blockified as a flex item and its
          line box makes the row 24px tall, which pushes the badge 1.5px off
          the mark's centre line. The badge is already `inline-flex` at the
          design's 20px, so it centres exactly.
        */}
        {window && <ClaimWindowBadge window={window} slot="attribution-trailing" />}
      </ZitadelLogin>
    </div>
  );
}

/**
 * The completion leg. The challenge is single-use and first-claim-wins, so
 * one visit must spend it exactly once: the ref gates the effect against
 * re-renders, `spendClaim` gates it across mounts, and only the explicit
 * `Try again` button can start another attempt.
 */
export function CompleteClaim({
  projectId,
  challengeId,
  window,
  residencies,
}: {
  projectId: string;
  challengeId: string;
  window?: ClaimWindow;
  /** The deployment's cells, none without (`ClaimFacts`). */
  residencies: readonly Residency[];
}) {
  const [outcome, setOutcome] = useState<ClaimOutcome | null>(null);
  const startedRef = useRef(false);

  const run = useCallback(
    (retrying: boolean) => {
      setOutcome(null);
      void spendClaim(projectId, challengeId, retrying).then((result) => {
        // The claim just granted a project. A projects list read before it
        // (`lib/session-cache.ts`) would pick the default without it, so
        // "Open the console" asks again.
        if (result.kind === "claimed") clearSessionCaches();
        setOutcome(result);
      });
    },
    [projectId, challengeId],
  );

  const retry = useCallback(() => run(true), [run]);

  useEffect(() => {
    if (startedRef.current) return;
    startedRef.current = true;
    run(false);
  }, [run]);

  if (!outcome) {
    return (
      <div className="text-muted-foreground flex items-center gap-2 text-sm" role="status">
        <Loader2 className="size-4 animate-spin" aria-hidden />
        Claiming your project…
      </div>
    );
  }

  // The window says how long is left to claim. Once the project is claimed —
  // by this attempt or an earlier one — there is nothing left to count down,
  // so the badge goes rather than contradicting the outcome above it.
  const settled = outcome.kind === "claimed" || outcome.kind === "already_claimed";
  return (
    <>
      <ClaimOutcomeCard outcome={outcome} retry={retry} />
      <ClaimFacts
        projectId={projectId}
        residencies={residencies}
        window={window}
        settled={settled}
      />
      {window && !settled && <ClaimWindowBadge window={window} />}
    </>
  );
}
