import { TriangleAlert } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import type { LostIssuer } from "@/features/deployments/oauth";
import { cn } from "@/lib/utils";

/** One issuer that stops answering: its origin or URL, and why it stops. */
export interface IssuerLoss {
  label: string;
  reason: string;
}

/** Lost issuers labelled by origin, each with the caller's words for its reason. */
export function lossesOf(
  lost: readonly LostIssuer[],
  reason: (lost: LostIssuer) => string,
): IssuerLoss[] {
  return lost.map((entry) => ({ label: entry.origin, reason: reason(entry) }));
}

/**
 * The warning a change shows before it turns off an issuer the project
 * serves now: each issuer with its reason, then what that costs the
 * applications using it. Nothing when nothing is lost.
 */
export function IssuerLossAlert({
  losses,
  className,
}: {
  losses: readonly IssuerLoss[];
  className?: string;
}) {
  if (losses.length === 0) return null;
  const one = losses.length === 1;
  return (
    <Alert className={cn("text-left", className)}>
      <TriangleAlert aria-hidden />
      <AlertTitle>OAuth sign-in will stop</AlertTitle>
      <AlertDescription>
        <ul className="flex flex-col gap-1">
          {losses.map((loss) => (
            <li key={loss.label}>
              <span className="font-medium break-all text-foreground">{loss.label}</span>:{" "}
              {loss.reason}
            </li>
          ))}
        </ul>
        <p>
          Applications that use the issuer on {one ? "this origin" : "these origins"} will no longer
          be able to start a new OAuth sign-in.
        </p>
      </AlertDescription>
    </Alert>
  );
}
