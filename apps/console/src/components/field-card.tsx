import type { ReactNode } from "react";

import { CARD_ACTION_BUTTON, DetailSection, FIELD_LABEL_RAIL } from "@/components/detail-page";
import { FormError } from "@/components/form-error";
import { Button } from "@/components/ui/button";
import { Field, FieldLabel } from "@/components/ui/field";

/**
 * A detail card that edits one field: the label on the detail cards' rail
 * beside the control, so the control starts where a read-only value does
 * (stacked above it below `sm`, where the rail would leave it no room), the
 * save's error, and Save at the card's end. A description goes under the
 * title, as `DetailSection` draws one.
 * `RenameCard` is the input case; a select or any other control goes in
 * `children`.
 */
export function FieldCard({
  id,
  title,
  label,
  description,
  error,
  canSave,
  pending,
  onSave,
  className,
  children,
}: {
  /** The control's id, which the label names. */
  id: string;
  /** The card's heading. */
  title: string;
  label: string;
  /** A sentence under the title, saying what the value does. */
  description?: ReactNode;
  error?: string;
  /** Whether there is a change to save. */
  canSave: boolean;
  pending: boolean;
  onSave: () => void;
  className?: string;
  /** The control, with `id`, taking the room beside the label (`min-w-0 flex-1`). */
  children: ReactNode;
}) {
  return (
    <DetailSection title={title} description={description} className={className}>
      <div className="flex flex-col gap-4.5">
        <Field
          orientation="horizontal"
          className="flex-col items-stretch sm:flex-row sm:items-center"
        >
          <FieldLabel htmlFor={id} className={`flex-none! ${FIELD_LABEL_RAIL}`}>
            {label}
          </FieldLabel>
          {children}
        </Field>
        <FormError message={error} />
        <div className="flex justify-end">
          {/* Secondary, small: the resting Save is the secondary fill, which
              `disabled:opacity-50` dims. Primary stays a bright call to action
              even greyed out. */}
          <Button
            variant="secondary"
            size="sm"
            className={CARD_ACTION_BUTTON}
            onClick={onSave}
            disabled={!canSave}
            loading={pending}
          >
            Save
          </Button>
        </div>
      </div>
    </DetailSection>
  );
}
