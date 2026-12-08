import { Link } from "@tanstack/react-router";

import { MONO_VALUE, SECONDARY_LINK } from "@/components/typography";
import { CliCommand, CLI_DEPLOY } from "@/components/cli-hint";
import {
  CARD_ACTION_BUTTON,
  DETAIL_VALUE,
  DETAIL_VALUE_EMPTY,
  DetailRow,
  DetailRows,
  DetailSection,
} from "@/components/detail-page";
import { IdText } from "@/components/id-text";
import { OriginLink } from "@/components/origin-link";
import { Button } from "@/components/ui/button";
import { DeploymentStatusBadge } from "@/features/deployments/components/deployment-status-badge";
import type { Deployment } from "@/features/deployments/deployment";
import { formatRecent } from "@/lib/date";

import type { CardRead } from "@/features/overview/api";

/**
 * What the project's primary origins serve now, as Vercel's Overview leads
 * with its production deployment: the release, when it went live and why, and
 * the origins serving it, each opening what it serves. The card's action is
 * Deployments, the history this is the head of.
 */
export function ProductionCard({ live }: { live: CardRead<Deployment | undefined> }) {
  return (
    <DetailSection
      title="Production"
      titleId="overview-production"
      role="region"
      aria-labelledby="overview-production"
      action={
        <Button asChild variant="secondary" size="sm" className={CARD_ACTION_BUTTON}>
          <Link to="/deployments">Deployments</Link>
        </Button>
      }
    >
      {live.error !== undefined ? (
        <p className={DETAIL_VALUE_EMPTY}>{live.error}</p>
      ) : live.value ? (
        <LiveDeployment deployment={live.value} />
      ) : (
        <p className={DETAIL_VALUE_EMPTY}>
          Nothing is live on this project&rsquo;s primary origins yet. Deploy a release from
          Deployments, or run <CliCommand>{CLI_DEPLOY}</CliCommand> in your app.
        </p>
      )}
    </DetailSection>
  );
}

function LiveDeployment({ deployment }: { deployment: Deployment }) {
  const { message } = deployment.metadata;
  const origins = deployment.targets.map((target) => target.origin);
  return (
    <DetailRows>
      <DetailRow align="center" label="Release">
        <span className="flex min-w-0 items-center gap-3">
          <Link
            to="/releases/$releaseId"
            params={{ releaseId: deployment.release_id }}
            className={`${SECONDARY_LINK} flex min-w-0`}
          >
            <IdText
              id={deployment.release_id}
              title={deployment.release_id}
              className={MONO_VALUE}
            />
          </Link>
          <DeploymentStatusBadge status={deployment.status} />
        </span>
      </DetailRow>
      <DetailRow align="center" label="Deployed">
        <time dateTime={deployment.deployed_at} className="text-sm text-foreground">
          {formatRecent(deployment.deployed_at)}
        </time>
      </DetailRow>
      {message && (
        <DetailRow label="Message">
          <p className={DETAIL_VALUE}>{message}</p>
        </DetailRow>
      )}
      <DetailRow label={origins.length === 1 ? "Origin" : "Origins"}>
        <ul className="flex min-w-0 flex-col gap-1">
          {origins.map((origin) => (
            <li key={origin} className="min-w-0">
              <OriginLink
                origin={origin}
                className="text-sm font-normal text-foreground"
                iconClassName="text-muted-foreground"
              />
            </li>
          ))}
        </ul>
      </DetailRow>
    </DetailRows>
  );
}
