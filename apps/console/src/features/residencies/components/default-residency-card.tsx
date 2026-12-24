import { useEffect, useState } from "react";

import { FieldCard } from "@/components/field-card";
import { useSubmit } from "@/hooks/use-submit";

import { setTeamDefaultResidency } from "@/features/residencies/api";
import { initialResidency, platformRegion, type Residency } from "@/features/residencies/model";
import { ResidencySelect } from "./residency-select";

/**
 * A platform team's default region (`default_residency`): the cell a project
 * created by one of its people goes to when they name none (root ADR 103
 * §11). Only a platform team has one, and only a deployment with cells offers
 * a choice, so the caller shows the card on those alone.
 *
 * A team that names none shows the platform's default cell, which is where
 * its projects go; saving writes the chosen cell explicitly.
 */
export function DefaultResidencyCard({
  teamId,
  value,
  residencies,
  onSaved,
}: {
  teamId: string;
  /** The team's `default_residency`, unset when it names none. */
  value: string | undefined;
  residencies: readonly Residency[];
  /** Reloads the team. */
  onSaved: () => Promise<void>;
}) {
  const current = initialResidency(residencies, value);
  const platform = platformRegion(residencies);
  const [chosen, setChosen] = useState(current);
  const save = useSubmit(async () => {
    if (!chosen) return;
    await setTeamDefaultResidency(teamId, chosen);
    await onSaved();
  }, "Could not save the team's default region.");
  const { clearError } = save;

  useEffect(() => {
    setChosen(current);
    clearError();
  }, [current, clearError]);

  return (
    <FieldCard
      id="team-default-residency"
      title="Default region"
      label="Region"
      description={`Where the team’s new projects keep their users and those users’ data, unless the person creating one chooses another region. The team and its members stay in the platform region${platform ? `, ${platform}` : ""}.`}
      error={save.error}
      canSave={chosen !== undefined && chosen !== current}
      pending={save.pending}
      onSave={() => void save.run()}
    >
      <ResidencySelect
        id="team-default-residency"
        residencies={residencies}
        value={chosen}
        onValueChange={setChosen}
        className="min-w-0 flex-1"
      />
    </FieldCard>
  );
}
