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
 */
export function UserPicker({
  id,
  selected,
  onSelect,
}: {
  id: string;
  selected: PickedUser | undefined;
  onSelect: (user: PickedUser) => void;
}) {
  const projectId = useRequiredProjectScope();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const typed = useDebounced(query.trim(), TYPING_PAUSE_MS);
  const [found, setFound] = useState<{ users: PickedUser[] } | "failed">();

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    fetchUsers(projectId, undefined, false, userFilter({ q: typed || undefined })).then(
      (page) => {
        if (cancelled) return;
        const users = page.users.map((user, index) => {
          const { id, name, secondary } = toUserRow(user, index, []);
          return { id, name, secondary };
        });
        setFound({ users });
      },
      () => {
        if (!cancelled) setFound("failed");
      },
    );
    return () => {
      cancelled = true;
    };
  }, [open, projectId, typed]);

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

function emptyLabel(found: { users: PickedUser[] } | "failed" | undefined): string {
  if (found === undefined) return "Loading users…";
  if (found === "failed") return "Could not load users.";
  return "No users found.";
}
