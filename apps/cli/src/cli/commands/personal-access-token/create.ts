import { Flags } from "@oclif/core";
import { z } from "zod";

import { PersonalAccessTokenService } from "@/lib/backend";
import { createMyPersonalAccessTokenBodyNameMax } from "@/lib/backend/schemas";
import { CommandGroups } from "@/cli/commands/groups";
import { PersonChangeCommand } from "@/cli/commands/bases";
import type { Admitted, CommandResult } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { filled, reads, type Refused, whole } from "@/cli/core/flags";
import { Promptable } from "@/cli/core/promptable";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { section } from "@/lib/ui";
import { Telemetered } from "@/cli/telemetry/telemetered";

/** The scope that creates a PAT, which no PAT holds (ADR 095 §5). */
const CREATE_SCOPE = "personal_access_token.create";

/**
 * Scopes a sign-in holds that are not the API's: they shape the grant, not
 * what a token may call, so no PAT is given them.
 */
const GRANT_SCOPES: ReadonlySet<string> = new Set(["offline_access", "openid", CREATE_SCOPE]);

/** The longest a PAT lives, and how long by default, in days (ADR 095 §3). */
const LIFETIME_MAX_DAYS = 90;
const LIFETIME_DEFAULT_DAYS = 30;

/** The longest name the API stores for a PAT. */
const NAME_MAX = createMyPersonalAccessTokenBodyNameMax;

/** A PAT's name, as the API bounds it: counted in characters, not UTF-16 units. */
const NAME_SCHEMA = filled.pipe(
  z.string().refine((name) => {
    return [...name].length <= NAME_MAX;
  }, `it is longer than ${NAME_MAX} characters`),
);

/** What `--name` says the PAT is called. */
const NAME = {
  schema: NAME_SCHEMA,
  refusal: {
    message: "Invalid {input}: {problem}",
    hint: "Pass a name of 1 to {max} characters that tells this token from your others.",
  },
  values: { max: NAME_MAX },
} as const satisfies Refused<string>;

/** How many days `--expires-in` gives the PAT. */
const EXPIRES_IN = {
  schema: whole.pipe(z.number().min(1).max(LIFETIME_MAX_DAYS)),
  refusal: {
    message: "{value} is not a valid {input}",
    hint: "Use a whole number of days from 1 to {max}; a token cannot be extended later.",
  },
  values: { max: LIFETIME_MAX_DAYS },
} as const satisfies Refused<number>;

/** How a scope the sign-in does not hold is refused, before the server would. */
const SCOPE_NOT_HELD_REFUSAL = {
  code: "E_VALIDATION",
  message: "Your sign-in does not hold {scope}, so a token it creates cannot either",
  hint: "Pick from the scopes your sign-in holds: {held}. To widen it, run `zitadel login` again and tick more on the consent page.",
  next: [{ id: "login" }],
} as const satisfies Refusal;

/** How a run is refused when the sign-in cannot create a PAT at all. */
const CANNOT_CREATE_REFUSAL = {
  code: "E_AUTH",
  message: `Your sign-in at {server} was not granted ${CREATE_SCOPE}`,
  hint: "Run `zitadel login` again and tick “create personal access tokens” on the consent page; it is never ticked for you.",
  next: [{ id: "login" }],
} as const satisfies Refusal;

/** Says the token cannot be read again. */
const SHOWN_ONCE =
  "This token is shown only once. Store it as a secret now, for example in your CI's secret store.";

/**
 * `zitadel personal-access-token create` — create a personal access token for a CI job or an
 * agent with no person at the keyboard (ADR 095). It acts as you, with the
 * scopes you give it and no more than your sign-in holds, until it expires
 * or you revoke it. The token is in this command's output and nowhere else.
 */
export default class PatCreate extends Telemetered(Promptable(PersonChangeCommand)) {
  static override description =
    "Create a personal access token for a CI job or an agent, acting as you.\n\nThe token carries the scopes you give it, never more than your sign-in holds, and expires after --expires-in days (at most 90). It is shown once. Send it as an Authorization: Bearer header to the API or the MCP endpoint.";
  static override group = CommandGroups.usersAndAccess;
  static override groupOrder = 11;

  static override examples = [
    '<%= config.bin %> personal-access-token create --name "Deploy from CI" --scope deployment.read --scope release.read',
    '<%= config.bin %> personal-access-token create --name "Nightly report" --scope project.read --expires-in 7 --json',
  ];
  static override flags = {
    name: Flags.custom<string>({ parse: reads(NAME) })({
      description: "A name that tells this token from your others.",
    }),
    scope: Flags.string({
      multiple: true,
      description:
        "A scope the token may be used with; repeat it for several. At most what your sign-in holds.",
    }),
    "expires-in": Flags.custom<number>({ parse: reads(EXPIRES_IN) })({
      description: `Days until the token stops working, 1 to ${LIFETIME_MAX_DAYS}. Defaults to ${LIFETIME_DEFAULT_DAYS}.`,
    }),
  };

  /**
   * Says what the token would be, without creating it or reading the sign-in.
   *
   * @param input - The flags of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ flags }: Admitted<typeof PatCreate>): Promise<CommandResult> {
    return dryRunResult({
      verb: "create",
      topic: "personal access token",
      body: {
        name: flags.name ?? "(asked)",
        scopes: flags.scope ?? ["(asked)"],
        expires_at: expiresAt(flags.expiresIn ?? LIFETIME_DEFAULT_DAYS, new Date()),
      },
      next: await this.realRun(),
    });
  }

  /**
   * Creates the token as the signed-in person. Each scope is checked against
   * the sign-in first, so a refusal names what it holds; the server checks
   * again, and alone when `ZITADEL_TOKEN` is the credential.
   *
   * @param input - The flags of the run.
   * @returns The run's envelope, with the token.
   */
  protected async apply({ flags }: Admitted<typeof PatCreate>): Promise<CommandResult> {
    // With ZITADEL_TOKEN the sign-in is not what is sent, so its scopes
    // decide nothing and the server checks alone.
    const signedIn = this.actsWithGivenToken() ? undefined : await this.signIn().stored();
    const service = await this.asYou(PersonalAccessTokenService);
    // A sign-in whose token answer named no scopes is checked by the server
    // alone.
    const recorded = signedIn?.scopes ?? [];
    const held = recorded.filter((scope) => {
      return !GRANT_SCOPES.has(scope);
    });
    if (recorded.length > 0 && !recorded.includes(CREATE_SCOPE)) {
      throw refusalError(CANNOT_CREATE_REFUSAL, { server: this.meta.source });
    }
    const name = await this.ask.text({
      name: "name",
      message: "What should this token be called?",
      placeholder: "Deploy from CI",
      flag: "--name",
      given: flags.name,
      retry: this.suggest({
        id: "personal-access-token:create",
        flags: { name: "Deploy from CI" },
      }),
      parse: (value) => {
        const parsed = NAME_SCHEMA.safeParse(value);
        return parsed.success
          ? { ok: true, value: parsed.data }
          : { ok: false, problem: parsed.error.issues[0]?.message ?? "it is not valid" };
      },
    });
    const scopes =
      flags.scope ??
      (await this.ask.multiselect<string>({
        name: "scopes",
        message:
          "Which scopes may the token be used with? Use Space to select and Enter to continue.",
        flag: "--scope",
        required: true,
        retry: this.suggest({
          id: "personal-access-token:create",
          flags: { name, scope: [held[0] ?? "project.read"] },
        }),
        options: held.map((scope) => {
          return { value: scope, label: scope };
        }),
      }));
    for (const scope of scopes) {
      if (recorded.length > 0 && !held.includes(scope)) {
        throw refusalError(SCOPE_NOT_HELD_REFUSAL, {
          scope,
          held: held.join(", ") || "none",
        });
      }
    }

    const created = await service.create({
      name,
      scopes: [...new Set(scopes)],
      expires_at: expiresAt(flags.expiresIn ?? LIFETIME_DEFAULT_DAYS, new Date()),
    });
    const title = `Created ${escapeControlCharacters(created.id)}`;
    return {
      status: "ok",
      data: { title, ...created },
      summary: {
        title,
        sections: [
          section(undefined, ["Name", escapeControlCharacters(created.name)]),
          section(undefined, ["Scopes", escapeControlCharacters(created.scopes.join(" "))]),
          section(undefined, ["Expires", escapeControlCharacters(created.expires_at)]),
        ],
        lines: [escapeControlCharacters(created.token), SHOWN_ONCE],
      },
      next: { commands: [this.suggest({ id: "personal-access-token:list" })] },
    };
  }
}

/**
 * The expiry `days` from `now`, to the second, as the API takes it.
 *
 * @param days - How many days the token lives.
 * @param now - The moment it is created.
 * @returns An RFC 3339 timestamp.
 */
function expiresAt(days: number, now: Date): string {
  return new Date(
    Math.floor(now.getTime() / 1000) * 1000 + days * 24 * 60 * 60 * 1000,
  ).toISOString();
}
