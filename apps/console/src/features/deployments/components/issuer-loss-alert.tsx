import { TriangleAlert } from "lucide-react";
import type { ReactNode } from "react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import type { LostIssuer } from "@/features/deployments/oauth";
import { cn } from "@/lib/utils";

/**
 * The warning's face, its inset counting the border. Muted only in dark: the
 * description's muted text fails contrast on it in light. `leading-5!`: the
 * description's `[&_p]:leading-relaxed` out-specifies a plain line height on
 * its paragraphs.
 */
function LossAlert({ className, children }: { className?: string; children: ReactNode }) {
  return (
    <Alert
      className={cn("px-[15px] py-[11px] text-left has-[>svg]:gap-x-2 dark:bg-muted", className)}
    >
      <TriangleAlert aria-hidden />
      <AlertTitle className="font-serif leading-5 font-normal tracking-normal">
        OAuth sign-in will stop
      </AlertTitle>
      <AlertDescription className="leading-5 [&_p]:leading-5!">{children}</AlertDescription>
    </Alert>
  );
}

/**
 * The warning a deployment drawer shows before it ends issuers the project
 * serves now: why, what that costs applications, and the origins, once per
 * reason. `off` is the sentence for the release that has OAuth disabled.
 * Nothing when nothing is lost.
 */
export function OriginLossAlert({ lost, off }: { lost: readonly LostIssuer[]; off: string }) {
  if (lost.length === 0) return null;
  const originsOf = (reason: LostIssuer["reason"]) =>
    lost.filter((entry) => entry.reason === reason).map((entry) => entry.origin);
  const disabled = originsOf("off");
  const dropped = originsOf("dropped");
  return (
    <LossAlert className="gap-y-1">
      {disabled.length > 0 && (
        <>
          <p>
            {off} Applications will no longer be able to start new OAuth sign-ins on{" "}
            {disabled.length === 1 ? "this origin" : "these origins"}:
          </p>
          <LostOrigins origins={disabled} />
        </>
      )}
      {dropped.length > 0 && (
        <>
          <p>
            {dropped.length === 1 ? "This origin is" : "These origins are"} not part of the restored
            deployment and will refuse sign-in until the next deploy. Applications will no longer be
            able to start new OAuth sign-ins on {dropped.length === 1 ? "it" : "them"}:
          </p>
          <LostOrigins origins={dropped} />
        </>
      )}
    </LossAlert>
  );
}

function LostOrigins({ origins }: { origins: readonly string[] }) {
  return (
    <ul className="font-medium text-foreground">
      {origins.map((origin) => (
        <li key={origin} className="wrap-anywhere">
          {origin}
        </li>
      ))}
    </ul>
  );
}

/**
 * The warning an edit or remove of an origin shows: the exact issuer URL it
 * ends, why, and what that costs applications.
 */
export function IssuerLossAlert({
  issuer,
  reason,
  className,
}: {
  issuer: string;
  reason: string;
  className?: string;
}) {
  return (
    <LossAlert className={className}>
      <p>
        <span className="font-medium wrap-anywhere text-foreground">{issuer}</span>: {reason}
      </p>
      <p>
        Applications that use the issuer on this origin will no longer be able to start a new OAuth
        sign-in.
      </p>
    </LossAlert>
  );
}
