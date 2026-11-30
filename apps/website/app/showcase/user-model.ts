import { partnerRuns } from "./runs";

// The project's user model as User management's recorded run left it after
// its first deploy (showcase/runs.ts): the two schema files in its repo,
// word for word, and the revision `schema list` gave each. The picture
// (user-model-frame.tsx) reads every field, mark, method and revision from
// here, never writes its own.

// .zitadel/schemas/default-human-user.json as `setup` wrote it.
const HUMAN_USER = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "description": "The default editable schema for human users.",
  "kind": "user-schema",
  "metaSchema": "https://zitadel.com/schemas/v1/user-schema.json",
  "objectType": "human-user",
  "properties": {
    "email": {
      "description": "The user's email address.",
      "format": "email",
      "type": "string",
      "x-unique": "project"
    }
  },
  "required": [
    "email"
  ],
  "title": "DefaultHumanUserSchema",
  "type": "object",
  "x-auth-methods": {
    "passkey": {
      "enabled": true
    },
    "password": {
      "enabled": true
    }
  },
  "x-identifier": "email"
}`;

// .zitadel/schemas/partner.json as the run added and deployed it.
const PARTNER = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "description": "Partners who resell the app.",
  "kind": "user-schema",
  "metaSchema": "https://zitadel.com/schemas/v1/user-schema.json",
  "objectType": "partner",
  "properties": {
    "email": {
      "description": "The partner's work email address.",
      "format": "email",
      "type": "string",
      "x-unique": "project"
    },
    "company": {
      "description": "The partner's company.",
      "type": "string"
    }
  },
  "required": [
    "email",
    "company"
  ],
  "title": "PartnerSchema",
  "type": "object",
  "x-auth-methods": {
    "password": {
      "enabled": true
    }
  },
  "x-identifier": "email"
}`;

type SchemaFile = {
  objectType: string;
  properties: Record<string, { format?: string; type?: string; "x-unique"?: string }>;
  required?: string[];
  "x-auth-methods"?: Record<string, { enabled?: boolean }>;
  "x-identifier"?: string;
};

/** One field of a user type: its name, its format, and how it is marked. */
export type UserField = {
  name: string;
  format?: string;
  required: boolean;
  unique: boolean;
  identifier: boolean;
};

/** A user type as the picture draws it. */
export type UserType = {
  objectType: string;
  file: string;
  fields: UserField[];
  methods: string[];
  revision: string;
};

// Each type's revision, from the `schema list` the run printed after the
// deploy: the table's rows, their columns two or more spaces apart.
const REVISIONS = new Map(
  (partnerRuns[1]?.output ?? []).slice(1).map((line) => {
    const [id = "", objectType = ""] = line.trim().split(/\s{2,}/);
    return [objectType, id];
  }),
);

function userType(file: string, source: string): UserType {
  const schema = JSON.parse(source) as SchemaFile;
  const required = new Set(schema.required ?? []);
  return {
    objectType: schema.objectType,
    file,
    fields: Object.entries(schema.properties).map(([name, property]) => ({
      name,
      format: property.format,
      required: required.has(name),
      unique: property["x-unique"] !== undefined,
      identifier: schema["x-identifier"] === name,
    })),
    methods: Object.entries(schema["x-auth-methods"] ?? {})
      .filter(([, method]) => method.enabled)
      .map(([name]) => name),
    revision: REVISIONS.get(schema.objectType) ?? "",
  };
}

/** The user types before the change, then the one it added. */
export const HUMAN_USER_TYPE = userType(".zitadel/schemas/default-human-user.json", HUMAN_USER);
export const PARTNER_TYPE = userType(".zitadel/schemas/partner.json", PARTNER);
