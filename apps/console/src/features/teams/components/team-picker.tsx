import { useCallback } from "react";

import { type PickerItem, SearchPicker } from "@/components/search-picker";
import { useRequiredProjectScope } from "@/features/projects/project-scope";

import { queryActiveTeams } from "../api";

/** As many teams as one opening of the picker lists; typing narrows them. */
const TEAM_LIMIT = 50;

const EMPTY = {
  loading: "Loading teams…",
  failed: "Could not load teams.",
  none: "No teams found.",
  leftOut: (searching: boolean) =>
    searching ? "Already on every matching team." : "Already on every team.",
};

/**
 * Picks one active team of the selected project, by a part of its name.
 * `excludeIds` leaves teams out, for one the user is already on.
 */
export function TeamPicker({
  id,
  excludeIds,
  selected,
  onSelect,
}: {
  id: string;
  excludeIds: string[];
  selected: PickerItem | undefined;
  onSelect: (team: PickerItem) => void;
}) {
  const projectId = useRequiredProjectScope();
  const search = useCallback(
    async (typed: string) => {
      const teams = await queryActiveTeams(projectId, {
        nameContains: typed || undefined,
        limit: TEAM_LIMIT,
      });
      const items = teams.filter((team) => !excludeIds.includes(team.id));
      return { items, leftOut: items.length < teams.length };
    },
    [projectId, excludeIds],
  );
  return (
    <SearchPicker
      id={id}
      label="Team"
      placeholder="Select team"
      searchPlaceholder="Search by name"
      empty={EMPTY}
      search={search}
      selected={selected}
      onSelect={onSelect}
    />
  );
}
