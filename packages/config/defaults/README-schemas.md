# `.zitadel/schemas/`

This folder contains your project's user schemas.

A user schema defines **what information is stored about a user** and
**how that type of user can authenticate**.

You can have as many schemas as you need. For example:

-   `customer.json`
-   `employee.json`
-   `admin.json`

Here's a simplified example:

``` json
{
  "objectType": "customer",
  "x-identifier": "email",
  "properties": {
    "email": {
      "type": "string",
      "format": "email",
      "x-unique": "project"
    },
    "firstName": {
      "type": "string"
    },
    "company": {
      "type": "string"
    }
  },
  "required": [
    "email",
    "firstName"
  ],
  "x-auth-methods": {
    "password": { "enabled": true },
    "passkey": { "enabled": true }
  }
}
```

Each schema is made up of four main sections:

## `objectType`

Identifies this type of user.

Once you've applied a schema for the first time, don't rename it.
Zitadel uses it to recognise future revisions of the same user type.

## `properties`

Defines the information stored for users of this type.

For example:

-   First name
-   Last name
-   Company
-   Phone number
-   Custom attributes

Every property becomes available to the rest of the identity system,
including the login.

A property's `format` is enforced for the standard JSON Schema formats, such as
`email`, `uri`, `uuid`, `date` and `date-time`. Any other format, such as `phone`,
is only a label: use `pattern` if the value must match it.

### How a property shows in the login

When sign-up asks for a property, the login component picks the input from
the property's keywords:

| Property | Shows as |
| --- | --- |
| `"type": "string"` | Text input |
| `"format": "email"` | Email input |
| `"format": "uri"` | URL input |
| `"format": "date"` | Date picker |
| `"format": "date-time"` | Date and time picker |
| `"format": "uuid"` | Text input that only accepts a UUID |
| `"enum": ["a", "b"]` | Dropdown with those values |
| `"type": "boolean"` | Checkbox; unticked saves `false` |
| `"type": "boolean", "const": true` | Checkbox marked `*` that must be ticked to continue, for accepting terms |

-   A property listed in `required` is marked `*` and can't be left empty.
    A plain checkbox is never marked: unticked is a valid answer.
-   `minLength` and `maxLength` are checked before the form is sent.
-   A property inside an object is named in `x-sign-up` by its path, such as
    `address.street`. It's required only when every level lists it in
    `required`. The object itself can't be named. It has no readable
    label: give it one with `locales`, or the login shows its key.
-   The login can't collect `integer`, `number` or `array` properties yet.
    Keep them out of `required` and `x-sign-up`, and set them through the API.
-   The label is the property name made readable, such as "First name" for
    `first_name`. Change it with the login component's `locales`, under
    `<step>.field.<property>`:
    https://preview.zitadel.com/docs/guides/customize-copy

## `required`

Lists which properties every user must provide.

Properties that aren't listed here are optional. Sign-up asks only for the
required ones, unless `x-sign-up` names more.

## `x-sign-up`

Lists what sign-up asks for beside the required properties, in order:

``` json
"x-sign-up": ["email", "firstName", "company"]
```

A required property the list leaves out is asked for all the same, since
nobody could be created without it. Leave the list out to ask for the required
properties only.

## `x-auth-methods`

Controls how users of this type can authenticate.

For example:

-   Password
-   Passkeys
-   Social login

------------------------------------------------------------------------

# Making changes

The most common workflow looks like this:

1.  Update your schema.
2.  Run `zitadel deploy --dry-run` to preview the changes.
3.  Run `zitadel deploy` to publish them.

The login follows the schema: sign-up asks for the properties the schema
requires and those that `x-sign-up` names, and sign-in offers the methods
that `x-auth-methods` enables. There is no other file to change with it.

------------------------------------------------------------------------

# Common changes

## Add a new field

Add it under `properties`.

If every user must provide it, also add it to `required`. If sign-up should
ask for it but users may leave it empty, name it in `x-sign-up` instead.

## Ask users to accept your terms

Add a boolean that must be `true`, and list it in `required` so every user
has accepted:

``` json
"properties": {
  "accept_terms": { "type": "boolean", "const": true }
},
"required": ["email", "accept_terms"]
```

Sign-up then shows the checkbox.

## Make a field optional

Remove it from `required`. Name it in `x-sign-up` if sign-up should keep
asking for it.

## Show a user's name

List the properties a user's name is made of in `x-display`, in order:
`"x-display": ["givenName", "familyName"]`. Your app reads the result as the
session's display name; without it, it has only the user's email. Users keep
the schema revision they signed up under, so the name shows for those who
sign up after you deploy it. The `consumer` and `business` use cases set it
for you.

## Turn password or passkey sign-in on and off

Run `zitadel sign-in passkey enable` (or `disable`, or `password`
instead of `passkey`). It sets `"enabled"` under `x-auth-methods` and
edits nothing else. Pass `--schema` with the schema's file name or its
`objectType` when this folder holds more than one schema.

The login offers what the schema enables once you deploy. Disabling the last
way to sign in asks first in a terminal, and is refused elsewhere unless you
pass `--force`.

Guide: https://preview.zitadel.com/docs/guides/sign-in-methods

## Create another user type

Create another JSON file in this directory.

------------------------------------------------------------------------

## Next step

Once you've updated your schema, publish it:

    zitadel deploy
