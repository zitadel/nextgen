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
import { type LiveConfiguration, shortCommit } from "@/features/configuration/configuration";
import { formatRecent } from "@/lib/date";

import type { CardRead } from "@/features/overview/api";

/**
 * What the project's primary origins serve now, as Vercel's Overview leads
 * with its production deployment: the version, since when it is live and why,
 * the commit it came from, and the origins serving it, each opening what it
 * serves. Its history is in git, so the card hands over to nothing.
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
        <LiveVersion configuration={live.value} />
      ) : (
        <p className={DETAIL_VALUE_EMPTY}>
          Nothing is live on this project&rsquo;s primary origins yet. Run{" "}
          <CliCommand>{CLI_DEPLOY}</CliCommand> in your app.
        </p>
      )}
    </DetailSection>
  );
}

function LiveVersion({ configuration }: { configuration: LiveConfiguration }) {
  const { version, applied_at: appliedAt, message, git_sha: gitSha, origins } = configuration;
  return (
    <DetailRows>
      {version && (
        <DetailRow align="center" label="Version">
          <span className={`${MONO_VALUE} text-foreground`}>{version}</span>
        </DetailRow>
      )}
      {appliedAt && (
        <DetailRow align="center" label="Live since">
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
