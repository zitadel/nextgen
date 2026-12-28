import type { ReactNode } from "react";

import { DETAIL_VALUE, DetailRow, DetailRows, DetailSection } from "@/components/detail-page";
import { platformRegion, type Residency } from "@/features/residencies/model";

/** What the project's cell keeps (root ADR 103 §1, §2). */
const PROJECT_REGION_DATA =
  "The project’s users, their sessions, its teams, login flows, applications, secrets and events.";

/**
 * What the platform keeps, whatever the project's region (root ADR 103 §4):
 * the registry's summary, the project's access, and the platform's people
 * with the `request.api` events of their calls.
 */
const PLATFORM_REGION_DATA =
  "A copy of the project’s name and origins, its members, roles and invitations, and the Zitadel accounts of the people who manage it, with a record of the requests they make.";

/** What a project in the platform's own region has kept there: all of it. */
const SHARED_REGION_DATA =
  "All of the project’s data: its users, their sessions, its teams, login flows, applications, secrets and events, its members, roles and invitations, and the Zitadel accounts of the people who manage it, with a record of the requests they make.";

/**
 * The places, each with what is kept there, for the layouts below: the
 * project's region and the platform's, or one when they are the same.
 */
function locations(region: string, residencies: readonly Residency[]) {
  const platform = platformRegion(residencies);
  if (platform === region) {
    return [{ label: `Region, ${region}`, data: SHARED_REGION_DATA }];
  }
  return [
    { label: `Project region, ${region}`, data: PROJECT_REGION_DATA },
    {
      label: platform ? `Platform region, ${platform}` : "Platform region",
      data: PLATFORM_REGION_DATA,
    },
  ];
}

/**
 * Which of a project's data its region keeps and which the platform's, under
 * the region picker of a new project. Only a deployment with cells has
 * regions, so the caller shows it on those alone.
 */
export function DataLocation({
  region,
  residencies,
}: {
  /** The project's region as a person reads it (`cellLabel`). */
  region: string;
  residencies: readonly Residency[];
}): ReactNode {
  return (
    <dl className="flex flex-col gap-2 text-xs leading-4">
      {locations(region, residencies).map(({ label, data }) => (
        <div key={label}>
          <dt className="font-medium text-foreground">{label}</dt>
          <dd className="text-muted-foreground">{data}</dd>
        </div>
      ))}
    </dl>
  );
}

/** {@link DataLocation} as a card of a project's settings. */
export function DataLocationCard({
  region,
  residencies,
}: {
  region: string;
  residencies: readonly Residency[];
}): ReactNode {
  return (
    <DetailSection
      title="Where data is kept"
      description="A project’s region is chosen when it is created and can’t be changed."
    >
      <DetailRows>
        {locations(region, residencies).map(({ label, data }) => (
          <DetailRow key={label} label={label}>
            <p className={DETAIL_VALUE}>{data}</p>
          </DetailRow>
        ))}
      </DetailRows>
    </DetailSection>
  );
}
