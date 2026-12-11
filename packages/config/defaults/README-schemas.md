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
including login and registration flows.

A property's `format` is enforced for the standard JSON Schema formats, such as
`email`, `uri`, `uuid`, `date` and `date-time`. Any other format, such as `phone`,
is only a label: use `pattern` if the value must match it.

### How a property shows in the login

When a login flow step lists a property, the login component picks the input
from the property's keywords:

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
-   `minLength` and `maxLength` are checked before the step is sent.
-   A property inside an object goes on a step by its path, such as
    `address.street`. It's required only when every level lists it in
    `required`. A step can't list the object itself. It has no readable
    label: give it one with `locales`, or the login shows its key.
-   The login can't collect `integer`, `number` or `array` properties yet.
    Keep them off login steps and set them through the API.
-   The label is the property name made readable, such as "First name" for
    `first_name`. Change it with the login component's `locales`, under
    `<step>.field.<property>`:
    https://preview.zitadel.com/docs/guides/customize-copy

## `required`

Lists which properties every user must provide.

Properties that aren't listed here are optional.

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
2.  If you've added, removed or renamed fields, update the corresponding
    login flow in `.zitadel/flows/`.
3.  Run `zitadel deploy --dry-run` to preview the changes.
4.  Run `zitadel deploy` to publish them.

## Why do I need to update the login flow?

The schema defines **what data exists**.

The login flow defines **when and where users are asked to provide that
data**.

For example, if you add a `company` property to your schema, users won't
see a new field on the registration form until you also update the
registration flow.

Likewise, if you remove or rename a property, you'll usually need to
update any login flows that reference it.

------------------------------------------------------------------------

# Common changes

## Add a new field

Add it under `properties`.

If every user must provide it, also add it to `required`.

Finally, update the login flow if users should be able to enter it.

## Ask users to accept your terms

Add a boolean that must be `true`, and list it in `required` so every user
has accepted:

``` json
"properties": {
  "accept_terms": { "type": "boolean", "const": true }
},
"required": ["email", "accept_terms"]
```

Then add `accept_terms` to the sign-up step of your login flow.

## Make a field optional

Remove it from `required`.

## Show a user's name

List the properties a user's name is made of in `x-display`, in order:
`"x-display": ["givenName", "familyName"]`. Your app reads the result as the
session's display name; without it, it has only the user's email. Users keep
the schema revision they signed up under, so the name shows for those who
sign up after you deploy it. The `consumer` and `business` use cases set it
for you.

## Turn password or passkey sign-in on and off

Run `zitadel auth-method passkey enable` (or `disable`, or `password`
instead of `passkey`). It sets `"enabled"` under `x-auth-methods` and
edits nothing else. Pass `--schema` with the schema's file name or its
`objectType` when this folder holds more than one schema.

The login flow must offer the method too, so edit it in
`.zitadel/flows/` as well. `enable` warns when no flow offers the method
yet. `disable` refuses while a flow still uses it, and lists the steps to
change first. Disabling the last way to sign in asks first in a
terminal, and is refused elsewhere unless you pass `--force`.

Guide: https://preview.zitadel.com/docs/guides/sign-in-methods

## Create another user type

Create another JSON file in this directory.

## Start from a different preset

`zitadel project create` writes this folder from a preset (`--preset
password-first`, `--preset passkey-first` or `--preset password-passkey`). The preset only decides the
starting point — everything in it is editable afterwards.

------------------------------------------------------------------------

## Next step

Once you've updated your schema, continue with:

    .zitadel/flows/

to update your login and registration flows.
