import { useCallback } from "react";

import { type PickerItem, SearchPicker } from "@/components/search-picker";
import { useRequiredProjectScope } from "@/features/projects/project-scope";

import { fetchUsers } from "@/features/users/api";
import { toUserRow, userFilter } from "@/features/users/list";

const EMPTY = {
  loading: "Loading users…",
  failed: "Could not load users.",
  none: "No users found.",
  // Members are dropped from one page of the search, so more may match.
  leftOut: () => "Everyone found is already a member. Search for someone else.",
};

/**
 * Picks one existing user of the selected project, by the start of an
 * identifier as on the Users list.
 *
 * `excludeTeamId` leaves out that team's active members. No filter asks for
 * the users outside a team, so the rows carry their teams (`expand: ["teams"]`)
 * and the members are dropped here. A user stays listed when their teams are
 * unknown: the expansion was refused, or their list was cut short.
 */
export function UserPicker({
  id,
  excludeTeamId,
  selected,
  onSelect,
}: {
  id: string;
  excludeTeamId?: string;
  selected: PickerItem | undefined;
  onSelect: (user: PickerItem) => void;
}) {
  const projectId = useRequiredProjectScope();
  const search = useCallback(
    async (typed: string) => {
      const page = await fetchUsers(
        projectId,
        undefined,
        excludeTeamId !== undefined,
        userFilter({ q: typed || undefined }),
      );
      const rows = page.users.map((user, index) => toUserRow(user, index, []));
      const items = rows
        .filter(
          ({ teams }) =>
            !teams.some((team) => team.id === excludeTeamId && team.status === "active"),
        )
        .map(({ id, name, secondary }) => ({ id, name, secondary }));
      return { items, leftOut: items.length < rows.length };
    },
    [projectId, excludeTeamId],
  );
  return (
    <SearchPicker
      id={id}
      label="User"
      placeholder="Select user"
      searchPlaceholder="Search by email or username"
      empty={EMPTY}
      search={search}
      selected={selected}
      onSelect={onSelect}
    />
  );
}
