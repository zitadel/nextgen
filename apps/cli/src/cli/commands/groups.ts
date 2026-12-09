/**
 * The groups the root help lists commands under, declared in print order and
 * named for the task a developer is on: get going, run a local server, manage
 * who has access, set up how people sign in, change the project's settings,
 * ship releases, reach the API and its events; then, as yourself, your
 * sign-in, your projects and the platform's own accounts; and last the CLI
 * itself. A heading is navigation only and never part of a command's syntax.
 * Every command declares its own group (`static group` on the class) so
 * nothing has to be registered centrally; oclif's own utilities
 * (`autocomplete`, `search`, …) declare none and are listed with the last
 * group.
 */
export const CommandGroups = {
  gettingStarted: "Getting started",
  localServer: "Local server",
  usersAndAccess: "Users and access",
  signIn: "Sign-in",
  projectSettings: "Project settings",
  releases: "Releases",
  apiAndEvents: "API and events",
  you: "You",
  projects: "Projects",
  platformAccounts: "Platform accounts",
  cli: "CLI",
} as const;

export type CommandGroup = (typeof CommandGroups)[keyof typeof CommandGroups];

/**
 * The halves of the root help. A project command acts on one project: the one
 * the folder is linked to, or the one `--project` names. A platform command
 * acts as you, and names no project to act on, or names it itself. The CLI's
 * own commands close the screen under no heading of their own.
 */
export const COMMAND_SECTIONS = [
  {
    heading: "Project commands",
    about: "Act on the project this folder is linked to, or on the one --project names.",
    groups: [
      CommandGroups.gettingStarted,
      CommandGroups.localServer,
      CommandGroups.usersAndAccess,
      CommandGroups.signIn,
      CommandGroups.projectSettings,
      CommandGroups.releases,
      CommandGroups.apiAndEvents,
    ],
  },
  {
    heading: "Platform commands",
    about: "Act as you, signed in with {bin} login or with a token in ZITADEL_TOKEN.",
    groups: [CommandGroups.you, CommandGroups.projects, CommandGroups.platformAccounts],
  },
  {
    groups: [CommandGroups.cli],
  },
] as const satisfies readonly Readonly<{
  heading?: string;
  about?: string;
  groups: readonly CommandGroup[];
}>[];

/** Every group, in print order. */
export const COMMAND_GROUPS: readonly CommandGroup[] = COMMAND_SECTIONS.flatMap((section) => {
  return section.groups;
});
