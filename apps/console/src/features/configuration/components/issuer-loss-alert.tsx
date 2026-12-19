import { TriangleAlert } from "lucide-react";
import type { ReactNode } from "react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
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
