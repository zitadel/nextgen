import type {
  GetMyUser200Attributes,
  UpdateMyUserBodyAttributes,
} from "@zitadel/api/generated/model";
import { apiErrorCode } from "@zitadel/api/runtime/fetch";
import {
  ReqInvalidError,
  UserAlreadyExistsError,
  UserConflictError,
} from "@zitadel/api/generated/errors";
import { css, html, nothing } from "lit";

import { localDateTimeToRfc3339, rfc3339ToLocalDateTime } from "../../internal/date-time.js";
import { t } from "../../styles/index.js";
import { patchMyUser, readMyUser, readMyUserSchema } from "../api-client.js";
import { capitaliseFirst, humaniseFieldName } from "../liquid.js";

import { errorDetails } from "./errors.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * The input a profile attribute is shown as.
 */
export type ProfileControl =
  | "text"
  | "email"
  | "url"
  | "number"
  | "date"
  | "date_time"
  | "select"
  | "checkbox";

/**
 * One attribute of the user, as the profile form shows it.
 */
export interface ProfileField {
  /**
   * The attribute's dot-joined path, such as `address.zip`.
   */
  readonly path: string;
  /**
   * The schema's `title`, else the property name made readable.
   */
  readonly label: string;
  /**
   * The input the attribute is shown as.
   */
  readonly control: ProfileControl;
  /**
   * The stored value as the input holds it. A checkbox holds `"true"` or `""`.
   */
  readonly value: string;
  /**
   * The members of the property's `enum`, for a select.
   */
  readonly options: readonly unknown[];
  /**
   * Whether the schema requires the attribute.
   */
  readonly required: boolean;
  /**
   * Whether the visitor can only look at the attribute.
   */
  readonly readOnly: boolean;
}

/**
 * What the profile section reads.
 */
export interface ProfileData {
  /**
   * The attributes of the user's schema, in the order the schema lists them.
   */
  readonly fields: readonly ProfileField[];
}

/**
 * A JSON object of unknown shape, as a schema document and an attribute tree are.
 */
type JsonObject = Readonly<Record<string, unknown>>;

/**
 * Whether a value is a JSON object, not an array or `null`.
 *
 * @param value - Any parsed JSON value.
 * @returns Whether it is an object.
 */
function isObject(value: unknown): value is JsonObject {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/**
 * The JSON type of a property. A type list such as `["string", "null"]` counts as its first
 * type that is not `null`.
 *
 * @param property - The property's schema.
 * @returns The type name, or `undefined` when the schema states none.
 */
function jsonType(property: JsonObject): unknown {
  const type = property.type;
  return Array.isArray(type) ? type.find((candidate) => candidate !== "null") : type;
}

/**
 * The values a choice offers. A nullable enum lists `null` too, which the server means as unset;
 * the choice never shows it as a value.
 *
 * @param property - The property's schema.
 * @returns The values of the enum, or none when the property has no enum.
 */
function enumChoices(property: JsonObject): readonly unknown[] {
  if (!Array.isArray(property.enum)) {
    return [];
  }
  return property.enum.filter((option) => option !== null);
}

/**
 * Picks the input of a property from its keywords, as the sign-up flow does.
 *
 * @param property - The property's schema.
 * @returns The input, or `undefined` for a type no input can edit, such as an array.
 */
function controlOf(property: JsonObject): ProfileControl | undefined {
  if (Array.isArray(property.enum)) {
    return "select";
  }
  const type = jsonType(property);
  if (type === "boolean") {
    return "checkbox";
  }
  if (type === "integer" || type === "number") {
    return "number";
  }
  if (type !== "string" && type !== undefined) {
    return undefined;
  }
  const formats: Readonly<Record<string, ProfileControl>> = {
    email: "email",
    uri: "url",
    date: "date",
    "date-time": "date_time",
  };
  return formats[String(property.format)] ?? "text";
}

/**
 * The text an input holds for a stored value.
 *
 * @param value - The stored attribute value.
 * @param control - The input it goes into.
 * @returns The text, empty when nothing is stored.
 */
function inputValue(value: unknown, control: ProfileControl): string {
  if (value === undefined || value === null) {
    return "";
  }
  if (control === "checkbox") {
    return value === true ? "true" : "";
  }
  if (control === "date_time") {
    return rfc3339ToLocalDateTime(String(value));
  }
  return typeof value === "object" ? JSON.stringify(value) : String(value);
}

/**
 * Lists the form fields of a user schema document, with the user's current values.
 *
 * Nested objects are flattened into their leaves. A property marked `readOnly`, one fixed by
 * `const` and one of a type no input can edit, such as an array, are read-only. A property marked
 * `writeOnly` is left out, because its value is not meant to be shown.
 *
 * @param schema - The schema document, or the schema of a nested object.
 * @param attributes - The user's attributes at the same depth.
 * @param parent - The path of the object being listed, empty for the root.
 * @param parentReadOnly - Whether the object being listed is read-only.
 * @returns The required fields in the order `required` lists them, then the others by name. The
 *   order of `properties` is not used, because the server does not keep it from read to read.
 */
export function profileFields(
  schema: JsonObject,
  attributes: JsonObject,
  parent = "",
  parentReadOnly = false,
): ProfileField[] {
  const properties = isObject(schema.properties) ? schema.properties : {};
  const required = Array.isArray(schema.required) ? schema.required : [];
  const rest = Object.entries(properties)
    .filter(([name]) => {
      return !required.includes(name);
    })
    .sort(([first], [second]) => {
      return first.localeCompare(second, "en");
    });
  const first = required.flatMap((name) => {
    return Object.entries(properties).filter(([property]) => {
      return property === name;
    });
  });
  return [...first, ...rest].flatMap(([name, property]) => {
    if (!isObject(property) || property.writeOnly === true) {
      return [];
    }
    const path = parent ? `${parent}.${name}` : name;
    const stored = attributes[name];
    const readOnly = parentReadOnly || property.readOnly === true || "const" in property;
    if (isObject(property.properties)) {
      return profileFields(property, isObject(stored) ? stored : {}, path, readOnly);
    }
    const control = controlOf(property);
    return [
      {
        path,
        label:
          typeof property.title === "string"
            ? property.title
            : capitaliseFirst(humaniseFieldName(name)),
        control: control ?? "text",
        value: inputValue(stored, control ?? "text"),
        options: enumChoices(property),
        required: required.includes(name),
        readOnly: readOnly || control === undefined,
      },
    ];
  });
}

/**
 * The attribute value that an input's text stands for. Text that is no number goes as it is, so
 * the server names the field in its refusal.
 *
 * @param field - The field that was edited.
 * @param text - What its input holds now.
 * @returns The value to send; `null`, which deletes the attribute, for an emptied input.
 */
function attributeValue(field: ProfileField, text: string): unknown {
  if (field.control === "checkbox") {
    return text === "true";
  }
  if (text === "") {
    return null;
  }
  if (field.control === "number") {
    const number = Number(text);
    return Number.isFinite(number) ? number : text;
  }
  if (field.control === "date_time") {
    return localDateTimeToRfc3339(text);
  }
  if (field.control === "select") {
    return field.options.find((option) => String(option) === text) ?? text;
  }
  return text;
}

/**
 * A copy of an attribute tree with one value set at a path, creating the objects on the way.
 *
 * @param target - The tree to copy.
 * @param path - The names that lead to the attribute, outermost first.
 * @param value - The value of the attribute.
 * @returns The new tree.
 */
function withValue(
  target: UpdateMyUserBodyAttributes,
  [name = "", ...rest]: readonly string[],
  value: UpdateMyUserBodyAttributes[string],
): UpdateMyUserBodyAttributes {
  const inner = (target[name] ?? {}) as UpdateMyUserBodyAttributes;
  return {
    ...target,
    [name]: rest.length === 0 ? value : withValue(inner, rest, value),
  };
}

/**
 * Builds the patch of a submitted form: only the attributes whose input changed, nested as the
 * schema nests them.
 *
 * @param fields - The fields as they were shown.
 * @param inputs - What each input holds now, by field path.
 * @returns The `attributes` of the request, empty when nothing changed.
 */
export function profileChanges(
  fields: readonly ProfileField[],
  inputs: ReadonlyMap<string, string>,
): UpdateMyUserBodyAttributes {
  return fields
    .filter((field) => {
      const input = inputs.get(field.path);
      return !field.readOnly && input !== undefined && input !== field.value;
    })
    .reduce<UpdateMyUserBodyAttributes>((changes, field) => {
      const value = attributeValue(field, inputs.get(field.path) as string);
      return withValue(changes, field.path.split("."), value);
    }, {});
}

/**
 * What the visitor is told about a refused save.
 */
interface ProfileRefusal {
  /**
   * The text above the section, or `undefined` for the general one.
   */
  readonly message: string | undefined;
  /**
   * The text under each refused field, by field path.
   */
  readonly fields: ReadonlyMap<string, string>;
}

/**
 * Turns the server's refusal of a patch into the texts of the form.
 *
 * `req.invalid` and `user.already_exists` name the failing attributes as `attributes.<path>`.
 *
 * @param error - What the request rejected with.
 * @param fields - The fields of the form, for their labels.
 * @returns The texts to show.
 */
function profileRefusal(
  error: unknown,
  fields: readonly ProfileField[],
  text: AccountSectionContext["text"],
): ProfileRefusal {
  if (error instanceof UserConflictError) {
    return {
      message: text("account.details.conflict"),
      fields: new Map(),
    };
  }
  const named = errorDetails(error).fields;
  const paths = new Set(Array.isArray(named) ? named.map(String) : []);
  const refused = fields.filter((field) => paths.has(`attributes.${field.path}`));
  const taken = error instanceof UserAlreadyExistsError;
  if (refused.length > 0) {
    const labels = refused.map((field) => field.label).join(", ");
    const fieldMessage = text(
      taken ? "account.details.field_taken" : "account.details.field_invalid",
    );
    return {
      message: text(taken ? "account.details.taken" : "account.details.invalid", {
        fields: labels,
      }),
      fields: new Map(refused.map((field) => [field.path, fieldMessage])),
    };
  }
  if (taken) {
    return {
      message: text("account.details.value_taken"),
      fields: new Map(),
    };
  }
  const invalid =
    error instanceof ReqInvalidError || apiErrorCode(error) === "user.attributes_invalid";
  return {
    message: invalid ? text("account.details.refused") : undefined,
    fields: new Map(),
  };
}

/**
 * An input of the profile form: any of the field, select and checkbox atoms.
 */
type ProfileInput = HTMLElement & {
  value: string;
  checked?: boolean;
  error: string;
  updateComplete: Promise<boolean>;
};

/**
 * Saves what changed in the submitted form, and marks the fields the server refuses.
 *
 * @param data - What the form was drawn from.
 * @param context - The helpers for calling the API and the texts.
 * @param form - The submitted form.
 */
async function save(
  data: ProfileData,
  context: AccountSectionContext,
  form: HTMLFormElement,
): Promise<void> {
  context.dismissNotice();
  const controls = [...form.querySelectorAll<ProfileInput>("[data-path]")];
  for (const control of controls) {
    control.error = "";
  }
  await Promise.all(
    controls.map((control) => {
      return control.updateComplete;
    }),
  );
  const invalid = controls.filter((control) => {
    return control.matches(":invalid");
  });
  if (invalid.length > 0) {
    for (const control of invalid) {
      control.error = context.text("account.details.field_invalid");
    }
    invalid[0]?.focus();
    return;
  }
  const inputs = new Map(
    controls.map((control) => {
      const path = control.dataset.path as string;
      if (control.localName === "zl-checkbox") {
        return [path, control.checked ? "true" : ""];
      }
      return [path, control.value];
    }),
  );
  const changes = profileChanges(data.fields, inputs);
  // The server refuses an empty patch.
  if (Object.keys(changes).length === 0) {
    return;
  }
  await context.write(
    (client, init) => {
      return patchMyUser(client, context.projectId, changes, init);
    },
    {
      successMessage: context.text("account.details.saved"),
      errorMessage: (error) => {
        const refusal = profileRefusal(error, data.fields, context.text);
        for (const control of controls) {
          control.error = refusal.fields.get(control.dataset.path as string) ?? "";
        }
        return refusal.message;
      },
    },
  );
}

/**
 * The autocomplete token of the profile attributes whose meaning a browser knows.
 */
const AUTOCOMPLETE_BY_PATH: Readonly<Record<string, string>> = {
  email: "email",
  givenName: "given-name",
  familyName: "family-name",
  phoneNumber: "tel",
};

/**
 * The autocomplete token of one field: the attribute's own token where the browser knows it, and
 * `off` for the rest, so no browser guesses a value for a field it cannot identify.
 *
 * @param field - The field.
 * @returns The token.
 */
function autocompleteOf(field: ProfileField): string {
  return AUTOCOMPLETE_BY_PATH[field.path] ?? "off";
}

/**
 * Draws one field of the form.
 *
 * @param field - The field.
 * @param context - The helpers for the texts of the section.
 * @returns The atom that shows it.
 */
function renderField(field: ProfileField, context: AccountSectionContext) {
  if (field.readOnly) {
    const yesOrNo = context.text(field.value ? "account.details.yes" : "account.details.no");
    return html`<zl-field
      part="control"
      name=${field.path}
      data-path=${field.path}
      label=${field.label}
      autocomplete=${autocompleteOf(field)}
      .value=${field.control === "checkbox" ? yesOrNo : field.value}
      readonly
    ></zl-field>`;
  }
  if (field.control === "checkbox") {
    return html`<zl-checkbox
      part="control"
      name=${field.path}
      data-path=${field.path}
      label=${field.label}
      autocomplete=${autocompleteOf(field)}
      value="true"
      .checked=${field.value === "true"}
    ></zl-checkbox>`;
  }
  if (field.control === "select") {
    return html`<zl-select
      part="control"
      name=${field.path}
      data-path=${field.path}
      label=${field.label}
      autocomplete=${autocompleteOf(field)}
      .options=${field.options.map((option) => {
        return { value: String(option), label: String(option) };
      })}
      .placeholder=${context.text("account.details.select")}
      .value=${field.value}
      .required=${field.required}
    ></zl-select>`;
  }
  return html`<zl-field
    part="control"
    name=${field.path}
    data-path=${field.path}
    label=${field.label}
    autocomplete=${autocompleteOf(field)}
    type=${field.control}
    bad-input-message=${context.text("error.incomplete_value")}
    .value=${field.value}
    .required=${field.required}
  ></zl-field>`;
}

/**
 * The signed-in user's own attributes, editable as far as their user schema allows.
 */
export const profileSection: AccountSection<ProfileData> = {
  id: "details",
  title: "account.details.title",
  emptyMessage: "account.details.empty",
  styles: css`
    .profile {
      display: flex;
      flex-direction: column;
      gap: ${t.spacing["4"]};
    }
  `,
  async load(context) {
    const [user, schema] = await Promise.all([
      context.read((client, init) => {
        return readMyUser(client, context.projectId, init);
      }),
      context.read((client, init) => {
        return readMyUserSchema(client, context.projectId, init);
      }),
    ]);
    const attributes: GetMyUser200Attributes = user.attributes;
    return { fields: profileFields(schema.schema, attributes) };
  },
  isEmpty(data) {
    return data.fields.length === 0;
  },
  render(data, context) {
    return html`
      <form
        part="form"
        class="profile"
        novalidate
        @submit=${(event: SubmitEvent) => {
          event.preventDefault();
          void save(data, context, event.currentTarget as HTMLFormElement);
        }}
      >
        ${data.fields.map((field) => renderField(field, context))}
        ${
          data.fields.some((field) => !field.readOnly)
            ? html`<zl-button
                part="action"
                type="submit"
                label=${context.text("account.details.save")}
                .loading=${context.busy}
              ></zl-button>`
            : nothing
        }
      </form>
    `;
  },
};
