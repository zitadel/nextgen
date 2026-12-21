import { useEffect, useState } from "react";

import { CARD_ACTION_BUTTON, DetailSection, FIELD_LABEL_RAIL } from "@/components/detail-page";
import { FormError } from "@/components/form-error";
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useSubmit } from "@/hooks/use-submit";

/**
 * The details card of a resource whose one editable field is its name, or
 * another single text value.
 *
 * The field follows `value`: a save re-runs the loader, and the draft resets
 * when the saved value changes, and when `resetKey` changes (a project
 * switch that leaves the stored value the same). The label sits on the detail
 * cards' rail beside the input, so the input starts where a read-only value
 * does, and stacks above it below `sm`, where the rail would leave the input
 * no room.
 */
export function RenameCard({
  id,
  title,
  description,
  label,
  value,
  hint,
  inputType,
  inputMode,
  placeholder,
  maxLength = 200,
  allowEmpty = false,
  resetKey,
  onSave,
  errorFallback,
  className,
}: {
  /** The input's id and name. */
  id: string;
  /** The card's heading, naming what is being renamed. */
  title: string;
  description?: string;
  label: string;
  value: string;
  hint?: string;
  inputType?: string;
  inputMode?: "url" | "text" | "email" | "search" | "tel" | "none" | "numeric" | "decimal";
  placeholder?: string;
  maxLength?: number;
  /** When true, an empty trimmed value can be saved (clears the field). */
  allowEmpty?: boolean;
  /** Extra identity the draft resets on, besides `value`. */
  resetKey?: string;
  /** Saves the trimmed value and reloads the record. */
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
  }, [value, resetKey, clearError]);

  const input = (
    <Input
      id={id}
      name={id}
      type={inputType}
      inputMode={inputMode}
      placeholder={placeholder}
      value={name}
      onChange={(event) => setName(event.target.value)}
      maxLength={maxLength}
      className={hint ? "min-w-0" : "min-w-0 flex-1"}
    />
  );

  return (
    <DetailSection title={title} description={description} className={className}>
      <div className="flex flex-col gap-4.5">
        <Field
          orientation="horizontal"
          className={
            hint
              ? "flex-col items-stretch sm:flex-row sm:items-start"
              : "flex-col items-stretch sm:flex-row sm:items-center"
          }
        >
          <FieldLabel
            htmlFor={id}
            className={
              hint ? `flex-none! pt-2 ${FIELD_LABEL_RAIL}` : `flex-none! ${FIELD_LABEL_RAIL}`
            }
          >
            {label}
          </FieldLabel>
          {hint ? (
            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
              {input}
              <FieldDescription className="text-xs leading-4">{hint}</FieldDescription>
            </div>
          ) : (
            input
          )}
        </Field>
        <FormError message={save.error} />
        <div className="flex justify-end">
          {/* Secondary, small: the resting Save is the secondary fill, which
              `disabled:opacity-50` dims. Primary stays a bright call to action
              even greyed out. */}
          <Button
            variant="secondary"
            size="sm"
            className={CARD_ACTION_BUTTON}
            onClick={() => void save.run()}
            disabled={!dirty || (!allowEmpty && trimmed === "")}
            loading={save.pending}
          >
            Save
          </Button>
        </div>
      </div>
    </DetailSection>
  );
}
