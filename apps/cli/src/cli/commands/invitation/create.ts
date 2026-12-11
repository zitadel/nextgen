import { Flags } from "@oclif/core";
import { z } from "zod";

import {
  type Invitation,
  type InvitationInput,
  type InvitationRelation,
  type InvitationType,
  InvitationService,
  invitationGrant,
  invitationRole,
} from "@/lib/backend";
import { createInvitationBodyOneOneMetadataNameMax, GetUserParams } from "@/lib/backend/schemas";
import { CommandGroups } from "@/cli/commands/groups";
import type { Admitted, CommandResult } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { filled, reads, type Refused } from "@/cli/core/flags";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { invitationIdSchema } from "./id";
import { Promptable } from "@/cli/core/promptable";
import { ChangeCommand } from "@/cli/commands/bases";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { relatedFlags } from "@/lib/suggestion/relations";

/** The product event a create or replace sends once the API confirms it (ADR 086 §9). */
const INVITATION_CREATED = "invitation_created";

/** The project roles an invitation can grant, least first. */
const RELATIONS = ["viewer", "editor", "admin"] as const satisfies readonly InvitationRelation[];

/** What each role lets the person who accepts do, for the prompt. */
const RELATION_HINTS: Readonly<Record<InvitationRelation, string>> = {
  viewer: "reads the project",
  editor: "changes the project's configuration",
  admin: "also manages who works on the project",
};

/** The invitation types this command can create (team_member is not implemented). */
const TYPES = ["project_member", "user_activation"] as const satisfies readonly InvitationType[];

/** The longest name the API stores for who an invitation is for. */
const NAME_MAX = createInvitationBodyOneOneMetadataNameMax;

/**
 * A name for who an invitation is for, as the API bounds it: counted in
 * characters, as the API's maxLength is, not UTF-16 units.
 */
const NAME_SCHEMA = filled.pipe(
  z.string().refine((name) => {
    return [...name].length <= NAME_MAX;
  }, `it is longer than ${NAME_MAX} characters`),
);

/** Who `--name` says the invitation is for. */
const NAME = {
  schema: NAME_SCHEMA,
  refusal: {
    message: "Invalid {input}: {problem}",
    hint: "Pass a name of 1 to {max} characters, or leave {input} out.",
  },
  values: {
    max: NAME_MAX,
  },
} as const satisfies Refused<string>;

/**
 * The invitation `--replaces` names, as the API spells an invitation id. It is
 * annotated because its `next` names this topic's list, which would make the
 * type circular.
 */
const REPLACES: Refused<string> = {
  schema: invitationIdSchema,
  refusal: {
    message: "Invalid {input}: {problem}",
    hint: "Find one with `zitadel invitation list`.",
    next: [{ id: "invitation:list" }],
  },
};

/**
 * The user `--user` names for a user-activation invitation. Annotated because
 * a `satisfies` next that names other commands would cycle through
 * `relatedFlags` into this flag's own `reads(USER)`.
 */
const USER: Refused<string> = {
  schema: filled.pipe(GetUserParams.shape.user_id),
  refusal: {
    message: "Invalid {input}: {problem}",
    hint: "Pass a user id from `zitadel user list` or `zitadel user create`.",
    next: [{ id: "user:list" }, { id: "user:create" }],
  },
};

/** How a `--replaces` naming an accepted invitation is refused. */
const REPLACES_ACCEPTED_REFUSAL: Refusal = {
  message: "{id} was already accepted, so there is nothing to replace",
  hint: "Create a new invitation instead.",
  next: [{ id: "invitation:create" }],
};

/**
 * How a user-activation create without `--user` is refused. Annotated because
 * a `next` that named this command's flags would cycle through `relatedFlags`.
 */
const USER_REQUIRED_REFUSAL: Refusal = {
  message: "A user-activation invitation needs --user",
  hint: "Pass --type user_activation --user <user_id>, or create a project-member invitation with --relation.",
  next: [{ id: "invitation:create", help: true }],
};

/**
 * How a project-member create without `--relation` is refused non-interactively.
 * Annotated like {@link USER_REQUIRED_REFUSAL}.
 */
const RELATION_REQUIRED_REFUSAL: Refusal = {
  message: "A project-member invitation needs --relation",
  hint: "Pass --relation viewer, editor or admin, or create a user-activation invitation with --type user_activation --user.",
  next: [{ id: "invitation:create", help: true }],
};

/**
 * How project-member flags on a user-activation create are refused. Annotated
 * like {@link USER_REQUIRED_REFUSAL}.
 */
const USER_ACTIVATION_FLAGS_REFUSAL: Refusal = {
  message: "A user-activation invitation cannot take --relation or --name",
  hint: "Pass --type user_activation --user <user_id>, or create a project-member invitation with --relation.",
  next: [{ id: "invitation:create", help: true }],
};

/**
 * How `--user` on a project-member create is refused. Annotated like
 * {@link USER_REQUIRED_REFUSAL}.
 */
const PROJECT_MEMBER_FLAGS_REFUSAL: Refusal = {
  message: "A project-member invitation cannot take --user",
  hint: "Pass --relation viewer, editor or admin, or create a user-activation invitation with --type user_activation --user.",
  next: [{ id: "invitation:create", help: true }],
};

/**
 * How a `--replaces` whose type the new invitation would not keep is refused.
 * Annotated like {@link USER_REQUIRED_REFUSAL}.
 */
const REPLACES_TYPE_REFUSAL: Refusal = {
  message: "{id} is a {replaced} invitation; a replacement must keep that type",
  hint: "Omit --type, or pass --type {replaced}. Create a new invitation instead of replacing when the type should change.",
  next: [{ id: "invitation:create", help: true }],
};

/**
 * How a user-activation `--replaces` with a different `--user` is refused.
 * Annotated like {@link USER_REQUIRED_REFUSAL}.
 */
const REPLACES_USER_REFUSAL: Refusal = {
  message: "{id} invites {original} to activate; a replacement must keep that user",
  hint: "Omit --user, or pass --user {original}. Create a new invitation for a different user.",
  next: [{ id: "invitation:create", help: true }],
};

/**
 * Wrong-flag refusals keyed by the type the run resolved to. Looked up once so
 * both intend paths refuse the same way.
 */
const WRONG_FLAGS = {
  user_activation: USER_ACTIVATION_FLAGS_REFUSAL,
  project_member: PROJECT_MEMBER_FLAGS_REFUSAL,
} as const satisfies Record<"user_activation" | "project_member", Refusal>;

/** Says the link cannot be read again, in the console's words. */
const SHOWN_ONCE = "This link is shown only once. Copy it now.";

/** What {@link InvitationCreate.intended} settles for a dry run or a real run. */
type Intended =
  | {
      kind: "project_member";
      name: string | undefined;
      relation: InvitationRelation;
      replaced: Invitation | undefined;
    }
  | {
      kind: "user_activation";
      userId: string;
      replaced: Invitation | undefined;
    };

/**
 * `zitadel invitation create` — invite someone into the project with a link, or
 * invite an existing user to activate with a login link.
 *
 * Asks who the invitation is for and which role it grants (project_member), or
 * which user to activate (user_activation), confirms, and prints the link. The
 * link is shown once: no later read returns it, so it is never recorded
 * anywhere but the output. `--replaces` makes a new link for an invitation that
 * was lost or expired, keeping its journey (ADR 086).
 */
export default class InvitationCreate extends Telemetered(Promptable(ChangeCommand)) {
  static override description =
    "Invite someone into the project, or invite a user to activate, with a link to share.";
  static override group = CommandGroups.usersAndAccess;
  static override groupOrder = 5;

  static override examples = [
    "<%= config.bin %> invitation create",
    '<%= config.bin %> invitation create --name "John Doe" --relation editor',
    "<%= config.bin %> invitation create --type user_activation --user user_01JCQK5R7T9V1X3Z5B7D9F1H3J",
    "<%= config.bin %> invitation create --replaces inv_01JCQK5R7T9V1X3Z5B7D9F1H3J --relation editor",
  ];
  static override flags = relatedFlags(
    {
      type: Flags.custom<InvitationType>({})({
        options: [...TYPES],
        description:
          "The invitation type. Defaults to project_member, or user_activation when --user is set.",
      }),
      user: Flags.custom<string>({ parse: reads(USER) })({
        description: "The existing user a user_activation invitation is for.",
      }),
      name: Flags.custom<string>({ parse: reads(NAME) })({
        description: "Who the invitation is for, shown to other administrators. Never matched.",
      }),
      relation: Flags.custom<InvitationRelation>({})({
        options: [...RELATIONS],
        description: "The project role whoever accepts receives (project_member).",
      }),
      replaces: Flags.custom<string>({ parse: reads(REPLACES) })({
        description: "The invitation this one replaces; the new one keeps its journey.",
      }),
    },
    {
      user: { exclusive: ["relation", "name"] },
      relation: { exclusive: ["user"] },
      name: { exclusive: ["user"] },
    },
  );

  /**
   * Says what the invitation would be, without sending it. Without
   * `--replaces` a dry run makes no request, so it needs no connection.
   *
   * @param input - The flags and arguments of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ flags }: Admitted<typeof InvitationCreate>): Promise<CommandResult> {
    const intended = await this.intended(flags);

    return dryRunResult({
      verb: "create",
      topic: "invitation",
      body: this.toCreateBody(intended),
      next: await this.realRun(),
    });
  }

  /**
   * Sends the invitation. A person is asked before the link is made; creating
   * is not destructive, and a script that passed its flags has already decided.
   *
   * @param input - The flags and arguments of the run.
   * @returns The run's envelope.
   */
  protected async apply({ flags }: Admitted<typeof InvitationCreate>): Promise<CommandResult> {
    const intended = await this.intended(flags);
    const invitationService = await this.service(InvitationService);
    if (
      !this.nonInteractive &&
      !(await this.ask.yesNo({
        name: "creation",
        message: this.confirmMessage(intended),
        initialValue: true,
      }))
    ) {
      return {
        status: "skipped",
        reason: "create-cancelled",
        data: {},
        summary: {
          title: "Nothing was created",
          sections: [],
        },
      };
    }

    const invitation = await invitationService.create(this.toCreateInput(intended, flags.replaces));
    this.trackEvent(INVITATION_CREATED, {
      role: invitationGrant(invitation),
      invitation_journey_id: invitation.journey_id,
    });

    const title = `Created ${escapeControlCharacters(invitation.id)}`;
    const roleLine =
      invitation.type === "user_activation"
        ? "Whoever opens it can set a password or passkey for this user. It expires in 72 hours."
        : `Whoever opens it gets the ${invitationRole(invitation)} role. It expires in 72 hours.`;

    return {
      status: "ok",
      data: { title, ...invitation },
      summary: {
        title,
        sections: [],
        lines: [escapeControlCharacters(invitation.link), roleLine, SHOWN_ONCE],
      },
      next: {
        commands: [
          this.suggest({
            id: "invitation:list",
            flags: { status: ["pending"] },
          }),
        ],
      },
    };
  }

  /**
   * What the invitation is for, settled the same way for a dry run and a real
   * run. The original is read before anything is asked, a dry run included, so
   * an accepted one is refused first and a dry run predicts what the run does.
   *
   * @param flags - The flags the command was given.
   * @returns The settled create intent.
   */
  private async intended(flags: Admitted<typeof InvitationCreate>["flags"]): Promise<Intended> {
    const replaced =
      flags.replaces === undefined
        ? undefined
        : await (await this.service(InvitationService)).get(flags.replaces);
    if (replaced?.status === "accepted") {
      throw refusalError(REPLACES_ACCEPTED_REFUSAL, { id: replaced.id });
    }

    const type = this.resolveType(flags, replaced);
    // A replacement must keep the original's type (and, for user_activation,
    // its user). The server should refuse a mismatch too; refuse here so dry
    // runs and interactive prompts never claim otherwise.
    if (replaced !== undefined && type !== replaced.type) {
      throw refusalError(REPLACES_TYPE_REFUSAL, {
        id: replaced.id,
        replaced: replaced.type,
      });
    }

    return type === "user_activation"
      ? this.intendUserActivation(flags, replaced)
      : this.intendProjectMember(flags, replaced);
  }

  /**
   * Resolves the invitation type from `--type`, `--user`, or a replacement's
   * inherited type. Defaults to project_member.
   *
   * @param flags - The flags the command was given.
   * @param replaced - The invitation `--replaces` named, when any.
   * @returns The type the run will create.
   */
  private resolveType(
    flags: Admitted<typeof InvitationCreate>["flags"],
    replaced: Invitation | undefined,
  ): "project_member" | "user_activation" {
    if (flags.type === "user_activation" || flags.type === "project_member") {
      return flags.type;
    }
    if (flags.user !== undefined) {
      return "user_activation";
    }
    if (replaced?.type === "user_activation") {
      return "user_activation";
    }
    return "project_member";
  }

  /**
   * Settles a user-activation create: refuse project-member flags, keep the
   * original user on replace, and ask for `--user` when a person can answer.
   *
   * @param flags - The flags the command was given.
   * @param replaced - The invitation `--replaces` named, when any.
   * @returns The settled user-activation intent.
   */
  private async intendUserActivation(
    flags: Admitted<typeof InvitationCreate>["flags"],
    replaced: Invitation | undefined,
  ): Promise<Extract<Intended, { kind: "user_activation" }>> {
    if (flags.relation !== undefined || flags.name !== undefined) {
      throw refusalError(WRONG_FLAGS.user_activation, {});
    }
    const originalUserId =
      replaced?.type === "user_activation" ? replaced.user_activation.user_id : undefined;
    if (flags.user !== undefined && originalUserId !== undefined && flags.user !== originalUserId) {
      throw refusalError(REPLACES_USER_REFUSAL, {
        id: replaced?.id ?? flags.replaces ?? "",
        original: originalUserId,
      });
    }
    const userId = flags.user ?? originalUserId;
    if (userId === undefined) {
      if (this.nonInteractive) {
        throw refusalError(USER_REQUIRED_REFUSAL, {});
      }
      const answered = await this.ask.text({
        name: "user",
        message: "Which user should this activation invitation be for?",
        flag: "--user",
        parse: (value) => {
          const parsed = GetUserParams.shape.user_id.safeParse(value.trim());
          return parsed.success
            ? { ok: true, value: parsed.data }
            : { ok: false, problem: parsed.error.issues[0]?.message ?? "it is not valid" };
        },
      });
      return { kind: "user_activation", userId: answered, replaced };
    }
    return { kind: "user_activation", userId, replaced };
  }

  /**
   * Settles a project-member create: refuse `--user`, ask for a name when a
   * person can answer, and take or ask for the role.
   *
   * @param flags - The flags the command was given.
   * @param replaced - The invitation `--replaces` named, when any.
   * @returns The settled project-member intent.
   */
  private async intendProjectMember(
    flags: Admitted<typeof InvitationCreate>["flags"],
    replaced: Invitation | undefined,
  ): Promise<Extract<Intended, { kind: "project_member" }>> {
    if (flags.user !== undefined) {
      throw refusalError(WRONG_FLAGS.project_member, {});
    }

    const answer =
      flags.name === undefined && replaced === undefined && !this.nonInteractive
        ? await this.ask.text({
            name: "name",
            message: "Who is this invitation for?",
            placeholder: "Shown to other administrators; leave blank to skip",
            flag: "--name",
            parse: (value) => {
              if (value.trim() === "") {
                return { ok: true, value: "" };
              }
              const parsed = NAME_SCHEMA.safeParse(value);
              return parsed.success
                ? { ok: true, value: parsed.data }
                : { ok: false, problem: parsed.error.issues[0]?.message ?? "it is not valid" };
            },
          })
        : undefined;
    const name = flags.name ?? (answer === "" ? undefined : answer);
    const relation =
      flags.relation ??
      (replaced?.type === "project_member" && this.nonInteractive
        ? replaced.project_member.relation
        : undefined) ??
      (this.nonInteractive
        ? (() => {
            throw refusalError(RELATION_REQUIRED_REFUSAL, {});
          })()
        : await this.ask.select({
            name: "relation",
            message: "Which role should whoever accepts receive on the project?",
            flag: "--relation",
            // help: true avoids naming this command's flags, which would cycle
            // through relatedFlags into the suggestion types.
            retry: this.suggest({
              id: "invitation:create",
              help: true,
            }),
            initialValue:
              replaced?.type === "project_member" ? replaced.project_member.relation : "viewer",
            options: RELATIONS.map((relationOption) => {
              return {
                value: relationOption,
                label: relationOption,
                hint: RELATION_HINTS[relationOption],
              };
            }),
          }));

    return {
      kind: "project_member",
      name,
      relation,
      replaced,
    };
  }

  /**
   * The confirmation a person answers before a real create.
   *
   * @param intended - The settled create intent.
   * @returns The yes/no question.
   */
  private confirmMessage(intended: Intended): string {
    const replacing =
      intended.replaced?.id === undefined ? "" : `, replacing ${intended.replaced.id}`;
    if (intended.kind === "user_activation") {
      return `Create a user-activation invitation for ${intended.userId}${replacing}?`;
    }
    const whom =
      (intended.name ?? intended.replaced?.metadata?.name) === undefined
        ? "an invitation"
        : `an invitation for ${intended.name ?? intended.replaced?.metadata?.name}`;
    return `Create ${whom} as ${intended.relation}${replacing}?`;
  }

  /**
   * The body a dry run reports for the settled intent.
   *
   * @param intended - The settled create intent.
   * @returns The create body without the one-shot link.
   */
  private toCreateBody(intended: Intended): Record<string, unknown> {
    if (intended.kind === "user_activation") {
      return {
        type: "user_activation",
        user_activation: { user_id: intended.userId },
        ...(intended.replaced === undefined
          ? {}
          : { replaces_invitation_id: intended.replaced.id }),
      };
    }
    return {
      type: "project_member",
      project_member: { relation: intended.relation },
      ...(intended.name === undefined ? {} : { metadata: { name: intended.name } }),
      ...(intended.replaced === undefined ? {} : { replaces_invitation_id: intended.replaced.id }),
    };
  }

  /**
   * The input {@link InvitationService.create} takes for the settled intent.
   *
   * @param intended - The settled create intent.
   * @param replaces - The `--replaces` flag value, when any.
   * @returns The service create input.
   */
  private toCreateInput(intended: Intended, replaces: string | undefined): InvitationInput {
    if (intended.kind === "user_activation") {
      return {
        type: "user_activation",
        userId: intended.userId,
        replaces,
      };
    }
    return {
      relation: intended.relation,
      name: intended.name,
      replaces,
    };
  }
}
