import { useEffect, useState } from "react";

import { FieldCard } from "@/components/field-card";
import { Input } from "@/components/ui/input";
import { useSubmit } from "@/hooks/use-submit";

/**
 * The details card of a resource whose one editable field is its name.
 *
 * The field follows `value`: a save re-runs the loader, and the draft resets
 * when the saved name changes. The card's layout is `FieldCard`'s.
 */
export function RenameCard({
  id,
  title,
  label,
  value,
  onSave,
  errorFallback,
  className,
}: {
  /** The input's id and name. */
  id: string;
  /** The card's heading, naming what is being renamed. */
  title: string;
  label: string;
  value: string;
  /** Saves the trimmed name and reloads the record. */
  onSave: (name: string) => Promise<void>;
  errorFallback: string;
  className?: string;
}) {
  const [name, setName] = useState(value);
  const trimmed = name.trim();
  const dirty = trimmed !== value;
  const save = useSubmit(() => onSave(trimmed), errorFallback);
  const { clearError } = save;

  useEffect(() => {
    setName(value);
    clearError();
  }, [value, clearError]);

  return (
    <FieldCard
      id={id}
      title={title}
      label={label}
      error={save.error}
      canSave={dirty && trimmed !== ""}
      pending={save.pending}
      onSave={() => void save.run()}
      className={className}
    >
      <Input
        id={id}
        name={id}
        value={name}
        onChange={(event) => setName(event.target.value)}
        maxLength={200}
        className="min-w-0 flex-1"
      />
    </FieldCard>
  );
}
