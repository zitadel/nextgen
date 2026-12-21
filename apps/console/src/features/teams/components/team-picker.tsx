import { useCallback, useRef } from "react";

import { type PickerItem, SearchPicker } from "@/components/search-picker";
import { useRequiredProjectScope } from "@/features/projects/project-scope";

import { fetchMemberTeamIds, queryActiveTeams } from "@/features/teams/api";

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
 * It leaves out the teams `excludeTeamsOf` is already an active member of,
 * which it reads whole, once per mount.
 */
export function TeamPicker({
  id,
  excludeTeamsOf,
  selected,
  onSelect,
}: {
  id: string;
  /** The id of the user a team is picked for. */
  excludeTeamsOf: string;
  selected: PickerItem | undefined;
  onSelect: (team: PickerItem) => void;
}) {
  const projectId = useRequiredProjectScope();
  // Read once and shared by every search; a failed read is asked again.
  const memberOf = useRef<{ userId: string; ids: Promise<Set<string>> }>(undefined);
  const search = useCallback(
    async (typed: string) => {
      if (memberOf.current?.userId !== excludeTeamsOf) {
        const read = { userId: excludeTeamsOf, ids: fetchMemberTeamIds(projectId, excludeTeamsOf) };
        read.ids.catch(() => {
          if (memberOf.current === read) memberOf.current = undefined;
        });
        memberOf.current = read;
      }
      const [teams, ids] = await Promise.all([
        queryActiveTeams(projectId, { nameContains: typed || undefined, limit: TEAM_LIMIT }),
        memberOf.current.ids,
      ]);
      const items = teams.filter((team) => !ids.has(team.id));
      return { items, leftOut: items.length < teams.length };
    },
    [projectId, excludeTeamsOf],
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
