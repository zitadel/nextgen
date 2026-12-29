import type { SignupChange, SignupField, SignupRules } from "@zitadel/sdk-core/zitadel";
import { Plus } from "lucide-react";
import { useState } from "react";

import {
  CARD_ACTION_BUTTON,
  DETAIL_VALUE,
  DetailRow,
  DetailRows,
  DetailSection,
} from "@/components/detail-page";
import { FormError } from "@/components/form-error";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useSubmit } from "@/hooks/use-submit";

const CHANGE_FAILED = "Could not change what sign-up asks for.";

/**
 * What signing up to the project takes: what the form asks for and the
 * password rules, as the primary origins serve them (`zitadel.signup.get`).
 * Every change is one `zitadel.signup.update`, live once it resolves.
 */
export function ProjectSignup({
  rules,
  onChange,
}: {
  /** The live rules, or why they could not be read. */
  rules: SignupRules | { error: string };
  /** Makes a change live and reloads the page's data. */
  onChange: (change: SignupChange) => Promise<void>;
}) {
  return (
    <DetailSection
      title="Sign-up"
      titleId="project-signup"
      role="region"
      aria-labelledby="project-signup"
    >
      {"error" in rules ? (
        <p className="text-sm leading-5 text-muted-foreground">{rules.error}</p>
      ) : (
        <DetailRows>
          <DetailRow label="Asks for">
            <AskedFields ask={rules.ask} onChange={onChange} />
          </DetailRow>
          <DetailRow label="Password length" align="control">
            {/* Keyed by the saved value, so a reload resets the draft. */}
            <MinimumLength
              key={rules.password.minLength}
              saved={rules.password.minLength}
              onChange={onChange}
            />
          </DetailRow>
          <DetailRow label="Password history">
            <span className={DETAIL_VALUE}>{historyRule(rules.password.historyDepth)}</span>
          </DetailRow>
        </DetailRows>
      )}
    </DetailSection>
  );
}

function historyRule(depth: number | undefined): string {
  if (depth === undefined) return "Reuse allowed";
  return `Prevent reuse of the last ${depth === 1 ? "password" : `${depth} passwords`}`;
}

function AskedFields({
  ask,
  onChange,
}: {
  ask: Record<string, SignupField>;
  onChange: (change: SignupChange) => Promise<void>;
}) {
  const [name, setName] = useState("");
  const [required, setRequired] = useState(false);
  const add = useSubmit(async () => {
    await onChange({ ask: { [name.trim()]: { type: "string", required } } });
    setName("");
    setRequired(false);
  }, CHANGE_FAILED);

  return (
    <div className="flex min-w-0 flex-1 flex-col gap-3">
      <ul className="flex flex-col gap-1.5">
        {Object.entries(ask).map(([name, field]) => (
          <AskedField
            key={name}
            label={field.title ?? name}
            required={field.required === true}
            onRemove={() => onChange({ ask: { [name]: null } })}
          />
        ))}
      </ul>
      <form
        className="flex flex-wrap items-center gap-3"
        onSubmit={(event) => {
          event.preventDefault();
          void add.run();
        }}
      >
        <Input
          aria-label="Field name"
          placeholder="company_name"
          value={name}
          onChange={(event) => setName(event.target.value)}
          className="min-w-0 flex-1"
        />
        <Label className="flex items-center gap-2">
          <Checkbox
            checked={required}
            onCheckedChange={(checked) => setRequired(checked === true)}
          />
          Required
        </Label>
        <Button
          type="submit"
          variant="outline"
          size="sm"
          className={CARD_ACTION_BUTTON}
          disabled={name.trim() === ""}
          loading={add.pending}
        >
          <Plus aria-hidden />
          Add field
        </Button>
      </form>
      <FormError message={add.error} />
    </div>
  );
}

function AskedField({
  label,
  required,
  onRemove,
}: {
  label: string;
  required: boolean;
  onRemove: () => Promise<void>;
}) {
  const remove = useSubmit(onRemove, CHANGE_FAILED);
  return (
    <li className="flex flex-col gap-1.5">
      <div className="flex items-center justify-between gap-2">
        <span className={DETAIL_VALUE}>
          {label}
          <span className="text-muted-foreground"> {required ? "Required" : "Optional"}</span>
        </span>
        <Button
          variant="ghost"
          size="sm"
          className={CARD_ACTION_BUTTON}
          aria-label={`Stop asking for ${label}`}
          loading={remove.pending}
          onClick={() => void remove.run()}
        >
          Remove
        </Button>
      </div>
      <FormError message={remove.error} />
    </li>
  );
}

function MinimumLength({
  saved,
  onChange,
}: {
  saved: number | undefined;
  onChange: (change: SignupChange) => Promise<void>;
}) {
  const [length, setLength] = useState(saved?.toString() ?? "");
  const minLength = Number(length);
  const save = useSubmit(
    () => onChange({ password: { minLength } }),
    "Could not change the minimum length.",
  );
  return (
    <form
      className="flex min-w-0 flex-1 flex-col gap-3"
      onSubmit={(event) => {
        event.preventDefault();
        void save.run();
      }}
    >
      <div className="flex items-center gap-3">
        <Input
          type="number"
          min={1}
          max={64}
          aria-label="Minimum password length"
          placeholder="No minimum"
          value={length}
          onChange={(event) => setLength(event.target.value)}
          className="w-28"
        />
        <span className="flex-1 text-sm text-muted-foreground">characters at least</span>
        <Button
          type="submit"
          aria-label="Save minimum password length"
          variant="secondary"
          size="sm"
          className={CARD_ACTION_BUTTON}
          disabled={length === "" || minLength === saved}
          loading={save.pending}
        >
          Save
        </Button>
      </div>
      <FormError message={save.error} />
    </form>
  );
}
