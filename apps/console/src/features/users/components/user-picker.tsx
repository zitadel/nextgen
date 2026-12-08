import { useEffect, useState } from "react";

import {
  Combobox,
  ComboboxAnchor,
  ComboboxContent,
  ComboboxPlaceholder,
  ComboboxTrigger,
  ComboboxValue,
} from "@/components/ui/combobox";
import { useRequiredProjectScope } from "@/features/projects/project-scope";
import { TYPING_PAUSE_MS, useDebounced } from "@/hooks/use-debounced";

import { fetchUsers } from "../api";
import { toUserRow, userFilter } from "../list";
import type { UserTeam } from "../model";

/** A user as the picker names them. */
export interface PickedUser {
  id: string;
  name: string;
  /** The identifier, where a display name leads. */
  secondary?: string;
}

/**
 * Picks one existing user of the selected project. The rows are the server's
 * answer to what is typed, the start of an identifier as on the Users list,
 * so the picker reaches every user and not only a first page.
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
  selected: PickedUser | undefined;
  onSelect: (user: PickedUser) => void;
}) {
  const projectId = useRequiredProjectScope();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const typed = useDebounced(query.trim(), TYPING_PAUSE_MS);
  const [found, setFound] = useState<Found | "failed">();

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    fetchUsers(
      projectId,
      undefined,
      excludeTeamId !== undefined,
      userFilter({ q: typed || undefined }),
    ).then(
      (page) => {
        if (cancelled) return;
        const rows = page.users.map((user, index) => toUserRow(user, index, []));
        const users = rows
          .filter(({ teams }) => !teams.some((team) => isActiveMember(team, excludeTeamId)))
          .map(({ id, name, secondary }) => ({ id, name, secondary }));
        setFound({ users, membersLeftOut: users.length < rows.length });
      },
      () => {
        if (!cancelled) setFound("failed");
      },
    );
    return () => {
      cancelled = true;
    };
  }, [open, projectId, typed, excludeTeamId]);

  const users = found && found !== "failed" ? found.users : [];
  return (
    <Combobox open={open} onOpenChange={setOpen}>
      <ComboboxAnchor asChild>
        <ComboboxTrigger
          id={id}
          label="User"
          open={open}
          className="w-full"
          onOpen={() => setOpen(true)}
        >
          {selected ? (
            <ComboboxValue>{selected.name}</ComboboxValue>
          ) : (
            <ComboboxPlaceholder>Select user</ComboboxPlaceholder>
          )}
        </ComboboxTrigger>
      </ComboboxAnchor>
      <ComboboxContent
        options={users.map((user) => ({
          value: user.id,
          label: user.name,
          description: user.secondary,
        }))}
        selected={selected ? [selected.id] : []}
        searchPlaceholder="Search by email or username"
        label="Users"
        emptyLabel={emptyLabel(found)}
        search={{ query, onQueryChange: setQuery }}
        onSelect={(value) => {
          const user = users.find((candidate) => candidate.id === value);
          if (user) onSelect(user);
        }}
        onClose={() => setOpen(false)}
      />
    </Combobox>
  );
}

interface Found {
  users: PickedUser[];
  /** True when the read held users who are already members. */
  membersLeftOut: boolean;
}

function isActiveMember(team: UserTeam, teamId: string | undefined): boolean {
  return team.id === teamId && team.status === "active";
}

function emptyLabel(found: Found | "failed" | undefined): string {
  if (found === undefined) return "Loading users…";
  if (found === "failed") return "Could not load users.";
  // Members are dropped from one page of the search, so more may match.
  if (found.membersLeftOut) return "Everyone found is already a member. Search for someone else.";
  return "No users found.";
}
