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

import { queryActiveTeams } from "../api";

/** As many teams as one opening of the picker lists; typing narrows them. */
const TEAM_LIMIT = 50;

export interface PickedTeam {
  id: string;
  name: string;
}

/**
 * Picks one active team of the selected project. The rows are the server's
 * answer to what is typed, so the picker reaches every team and not only a
 * first page. `excludeIds` leaves teams out, for one the user is already on.
 */
export function TeamPicker({
  id,
  excludeIds,
  selected,
  onSelect,
}: {
  id: string;
  excludeIds: string[];
  selected: PickedTeam | undefined;
  onSelect: (team: PickedTeam) => void;
}) {
  const projectId = useRequiredProjectScope();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const typed = useDebounced(query.trim(), TYPING_PAUSE_MS);
  const [found, setFound] = useState<PickedTeam[] | "failed">();

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    queryActiveTeams(projectId, { nameContains: typed || undefined, limit: TEAM_LIMIT }).then(
      (teams) => {
        if (!cancelled) setFound(teams);
      },
      () => {
        if (!cancelled) setFound("failed");
      },
    );
    return () => {
      cancelled = true;
    };
  }, [open, projectId, typed]);

  const all = found && found !== "failed" ? found : [];
  const teams = all.filter((team) => !excludeIds.includes(team.id));
  return (
    <Combobox open={open} onOpenChange={setOpen}>
      <ComboboxAnchor asChild>
        <ComboboxTrigger
          id={id}
          label="Team"
          open={open}
          className="w-full"
          onOpen={() => setOpen(true)}
        >
          {selected ? (
            <ComboboxValue>{selected.name}</ComboboxValue>
          ) : (
            <ComboboxPlaceholder>Select team</ComboboxPlaceholder>
          )}
        </ComboboxTrigger>
      </ComboboxAnchor>
      <ComboboxContent
        options={teams.map((team) => ({ value: team.id, label: team.name }))}
        selected={selected ? [selected.id] : []}
        searchPlaceholder="Search by name"
        label="Teams"
        emptyLabel={emptyLabel(found, teams.length < all.length, typed !== "")}
        search={{ query, onQueryChange: setQuery }}
        onSelect={(value) => {
          const team = teams.find((candidate) => candidate.id === value);
          if (team) onSelect(team);
        }}
        onClose={() => setOpen(false)}
      />
    </Combobox>
  );
}

function emptyLabel(
  found: PickedTeam[] | "failed" | undefined,
  leftOut: boolean,
  searching: boolean,
): string {
  if (found === undefined) return "Loading teams…";
  if (found === "failed") return "Could not load teams.";
  if (leftOut) return searching ? "Already on every matching team." : "Already on every team.";
  return "No teams found.";
}
