import { MONO_VALUE } from "@/components/typography";
import { CliCommand, CLI_DEPLOY } from "@/components/cli-hint";
import {
  DETAIL_VALUE,
  DETAIL_VALUE_EMPTY,
  DetailRow,
  DetailRows,
  DetailSection,
} from "@/components/detail-page";
import { OriginLink } from "@/components/origin-link";
import {
  type LiveConfiguration,
  shortCommit,
  shortRevision,
} from "@/features/configuration/configuration";
import { formatRecent } from "@/lib/date";

import type { CardRead } from "@/features/overview/api";

/**
 * What the project's primary origins serve now, as Vercel's Overview leads
 * with its production deployment: the revision, when it was applied and why,
 * the commit it came from, and the origins serving it, each opening what it
 * serves. Only `zitadel deploy` changes it, and its history is in git, so the
 * card hands over to nothing.
 */
export function ProductionCard({ live }: { live: CardRead<LiveConfiguration | undefined> }) {
  return (
    <DetailSection
      title="Production"
      titleId="overview-production"
      role="region"
      aria-labelledby="overview-production"
    >
      {live.error !== undefined ? (
        <p className={DETAIL_VALUE_EMPTY}>{live.error}</p>
      ) : live.value ? (
        <LiveRevision configuration={live.value} />
      ) : (
        <p className={DETAIL_VALUE_EMPTY}>
          Nothing is live on this project&rsquo;s primary origins yet. Run{" "}
          <CliCommand>{CLI_DEPLOY}</CliCommand> in your app.
        </p>
      )}
    </DetailSection>
  );
}

function LiveRevision({ configuration }: { configuration: LiveConfiguration }) {
  const { revision, applied_at: appliedAt, message, git_sha: gitSha, origins } = configuration;
  return (
    <DetailRows>
      {revision && (
        <DetailRow align="center" label="Revision">
          <span className={`${MONO_VALUE} text-foreground`} title={revision}>
            {shortRevision(revision)}
          </span>
        </DetailRow>
      )}
      {appliedAt && (
        <DetailRow align="center" label="Deployed">
          <time dateTime={appliedAt} className="text-sm text-foreground">
            {formatRecent(appliedAt)}
          </time>
        </DetailRow>
      )}
      {message && (
        <DetailRow label="Message">
          <p className={DETAIL_VALUE}>{message}</p>
        </DetailRow>
      )}
      {gitSha && (
        <DetailRow align="center" label="Commit">
          <span className="flex min-w-0 items-center gap-2">
            <span className={`${MONO_VALUE} text-foreground`} title={gitSha}>
              {shortCommit(gitSha)}
            </span>
            {configuration.git_dirty && (
              <span className="text-sm text-muted-foreground">with uncommitted changes</span>
            )}
          </span>
        </DetailRow>
      )}
      <DetailRow label={origins.length === 1 ? "Origin" : "Origins"}>
        {origins.length === 0 ? (
          <p className={DETAIL_VALUE_EMPTY}>None until the next deploy</p>
        ) : (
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
        )}
      </DetailRow>
    </DetailRows>
  );
}
