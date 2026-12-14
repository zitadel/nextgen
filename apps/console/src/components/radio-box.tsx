import { type ReactNode, useId } from "react";

import { Field, FieldContent, FieldDescription, FieldLabel, FieldTitle } from "./ui/field";
import { RadioGroupItem } from "./ui/radio-group";

/**
 * The label's own card at the design's 12px inset, border included. `!`: the
 * label's `[&>*]:data-[slot=field]:p-4` is a variant and out-specifies a
 * plain padding.
 * The chosen box keeps the input border; the label's own `border-primary` is a
 * solid highlight the design does not draw. The text is the sans face: the
 * label it sits in is the display face, which its children would inherit.
 */
const BOX = "font-sans has-data-[state=checked]:border-input [&>*]:data-[slot=field]:p-[11px]!";

/**
 * One choice of a `RadioGroup` as a box: its label with an optional badge, a
 * description, and details such as the origins it stands for. The whole box
 * is the radio's label; the radio sits at its end, or at its start.
 */
export function RadioBox({
  value,
  label,
  name,
  badge,
  description,
  details,
  control = "end",
}: {
  value: string;
  label: string;
  /** The radio's accessible name, where the label alone does not tell two choices apart. */
  name?: string;
  /** Beside the label. */
  badge?: ReactNode;
  description?: ReactNode;
  details?: ReactNode;
  /** Which end of the box the radio sits at. */
  control?: "start" | "end";
}) {
  const id = useId();
  const labelId = `${id}-label`;
  const descriptionId = `${id}-description`;
  const radio = (
    <RadioGroupItem
      value={value}
      id={id}
      // `mt-0!`: the field's `[role=radio]:mt-px` sets it off the box's inset.
      className="mt-0!"
      // Named outright: the wrapping label would name it by everything in the box.
      aria-label={name}
      aria-labelledby={name ? undefined : labelId}
      aria-describedby={description && !name ? descriptionId : undefined}
    />
  );
  return (
    <FieldLabel htmlFor={id} className={BOX}>
      <Field orientation="horizontal">
        {control === "start" && radio}
        <FieldContent className="min-w-0 gap-1 pt-px">
          <div className="flex items-center gap-1">
            <FieldTitle id={labelId} className="leading-none font-medium">
              {label}
            </FieldTitle>
            {badge}
          </div>
          {description && (
            <FieldDescription id={descriptionId} className="mt-0! leading-5">
              {description}
            </FieldDescription>
          )}
          {details}
        </FieldContent>
        {control === "end" && radio}
      </Field>
    </FieldLabel>
  );
}
