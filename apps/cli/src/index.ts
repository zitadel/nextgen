import type { Command } from "@oclif/core";

import { Autocomplete, Commands, Help, Version, Which } from "./cli/commands/built-in";
import Api from "./cli/commands/api/index";
import ApiLs from "./cli/commands/api/ls";
import ApplicationCreate from "./cli/commands/application/create";
import ApplicationSetLogin from "./cli/commands/application/set-login";
import AuthMethodPasskeyDisable from "./cli/commands/auth-method/passkey/disable";
import AuthMethodPasskeyEnable from "./cli/commands/auth-method/passkey/enable";
import AuthMethodPasswordDisable from "./cli/commands/auth-method/password/disable";
import AuthMethodPasswordEnable from "./cli/commands/auth-method/password/enable";
import AuthMethodSsoDisable from "./cli/commands/auth-method/sso/disable";
import AuthMethodSsoEnable from "./cli/commands/auth-method/sso/enable";
import BrandingEject from "./cli/commands/branding/eject";
import PolicyTest from "./cli/commands/policy/test";
import Claim from "./cli/commands/claim";
import Console from "./cli/commands/server/console";
import Deploy from "./cli/commands/deploy";
import Apply from "./cli/commands/apply";
import LoginsCreate from "./cli/commands/logins/create";
import LoginsList from "./cli/commands/logins/list";
import LoginsRevert from "./cli/commands/logins/revert";
import LoginsStatus from "./cli/commands/logins/status";
import LoginsUpdate from "./cli/commands/logins/update";
import DeploymentCreate from "./cli/commands/deployment/create";
import DeploymentGet from "./cli/commands/deployment/get";
import DeploymentList from "./cli/commands/deployment/list";
import DeploymentRollback from "./cli/commands/deployment/rollback";
import Doctor from "./cli/commands/doctor/index";
import Env from "./cli/commands/env/index";
import EnvList from "./cli/commands/env/list";
import InvitationCancel from "./cli/commands/invitation/cancel";
import InvitationCreate from "./cli/commands/invitation/create";
import InvitationGet from "./cli/commands/invitation/get";
import InvitationList from "./cli/commands/invitation/list";
import Login from "./cli/commands/login";
import Logout from "./cli/commands/logout";
import Logs from "./cli/commands/server/logs";
import OriginAdd from "./cli/commands/origin/add";
import OriginList from "./cli/commands/origin/list";
import OriginRm from "./cli/commands/origin/rm";
import PatCreate from "./cli/commands/personal-access-token/create";
import PatList from "./cli/commands/personal-access-token/list";
import PatRevoke from "./cli/commands/personal-access-token/revoke";
import Preview from "./cli/commands/preview/index";
import PlatformAdminList from "./cli/commands/platform/admin/list";
import PlatformTeamMemberAdd from "./cli/commands/platform/team/member/add";
import PlatformTeamMemberRm from "./cli/commands/platform/team/member/rm";
import PlatformTeamRoleGet from "./cli/commands/platform/team/role/get";
import PlatformTeamRoleRm from "./cli/commands/platform/team/role/rm";
import PlatformTeamRoleSet from "./cli/commands/platform/team/role/set";
import ProjectCreate from "./cli/commands/project/create";
import ProjectUse from "./cli/commands/project/use";
import PreviewList from "./cli/commands/preview/list";
import PreviewRm from "./cli/commands/preview/rm";
import Pull from "./cli/commands/pull";
import ReleaseCreate from "./cli/commands/release/create";
import ReleaseRevoke from "./cli/commands/release/revoke";
import Reset from "./cli/commands/server/reset";
import { RESOURCE_COMMANDS, type ResourceTable } from "./cli/commands/resources";
import ResourcesList from "./cli/commands/resources-list";
import SettingsOauthEnable from "./cli/commands/settings/oauth/enable";
import Start from "./cli/commands/server/start";
import Status from "./cli/commands/server/status";
import Stop from "./cli/commands/server/stop";
import TeamMemberAdd from "./cli/commands/team/member/add";
import TeamMemberRm from "./cli/commands/team/member/rm";
import Upgrade from "./cli/commands/upgrade";
import VariableGet from "./cli/commands/variable/get";
import VariableList from "./cli/commands/variable/list";
import VariableResolve from "./cli/commands/variable/resolve";
import VariableRm from "./cli/commands/variable/rm";
import VariableSet from "./cli/commands/variable/set";
import { answeringToPlurals } from "./lib/oclif/plural-aliases";

/**
 * The hand-written commands of the explicit oclif command table
 * (`oclif.commands.strategy: "explicit"` in `package.json`). Keys are command
 * ids with `:` as the topic separator; oclif renders them with the configured
 * space separator (`user list`). The resource commands (`user`, `team`,
 * `session`, …) come from the registry in `cli/commands/resources.ts`, so a new
 * backend resource is one registry entry.
 */
export const WORKFLOW_COMMANDS = {
  autocomplete: Autocomplete,
  commands: Commands,
  help: Help,
  version: Version,
  which: Which,
  api: Api,
  claim: Claim,
  console: Console,
  apply: Apply,
  deploy: Deploy,
  doctor: Doctor,
  env: Env,
  login: Login,
  logout: Logout,
  logs: Logs,
  preview: Preview,
  pull: Pull,
  reset: Reset,
  resources: ResourcesList,
  start: Start,
  status: Status,
  stop: Stop,
  upgrade: Upgrade,
  "auth-method:password:enable": AuthMethodPasswordEnable,
  "auth-method:password:disable": AuthMethodPasswordDisable,
  "auth-method:passkey:enable": AuthMethodPasskeyEnable,
  "auth-method:passkey:disable": AuthMethodPasskeyDisable,
  "auth-method:sso:enable": AuthMethodSsoEnable,
  "auth-method:sso:disable": AuthMethodSsoDisable,
  "api:ls": ApiLs,
  "application:create": ApplicationCreate,
  "application:set-login": ApplicationSetLogin,
  "branding:eject": BrandingEject,
  "deployment:create": DeploymentCreate,
  "deployment:get": DeploymentGet,
  "deployment:list": DeploymentList,
  "deployment:rollback": DeploymentRollback,
  "env:list": EnvList,
  "invitation:cancel": InvitationCancel,
  "invitation:create": InvitationCreate,
  "invitation:get": InvitationGet,
  "invitation:list": InvitationList,
  "logins:create": LoginsCreate,
  "logins:list": LoginsList,
  "logins:revert": LoginsRevert,
  "logins:status": LoginsStatus,
  "logins:update": LoginsUpdate,
  "origin:add": OriginAdd,
  "origin:list": OriginList,
  "origin:rm": OriginRm,
  "personal-access-token:create": PatCreate,
  "personal-access-token:list": PatList,
  "personal-access-token:revoke": PatRevoke,
  "policy:test": PolicyTest,
  "preview:list": PreviewList,
  "preview:rm": PreviewRm,
  "platform:admin:list": PlatformAdminList,
  "platform:team:member:add": PlatformTeamMemberAdd,
  "platform:team:member:rm": PlatformTeamMemberRm,
  "platform:team:role:get": PlatformTeamRoleGet,
  "platform:team:role:rm": PlatformTeamRoleRm,
  "platform:team:role:set": PlatformTeamRoleSet,
  "project:create": ProjectCreate,
  "project:use": ProjectUse,
  "release:create": ReleaseCreate,
  "release:revoke": ReleaseRevoke,
  "settings:oauth:enable": SettingsOauthEnable,
  "team:member:add": TeamMemberAdd,
  "team:member:rm": TeamMemberRm,
  "variable:set": VariableSet,
  "variable:get": VariableGet,
  "variable:list": VariableList,
  "variable:rm": VariableRm,
  "variable:resolve": VariableResolve,
} as const satisfies Record<string, typeof Command>;

/**
 * The nouns whose commands answer to no plural, and why. Every other
 * `<noun> <verb>` command also runs as `<plural> <verb>`, which nothing lists.
 */
export const NO_PLURAL: Readonly<Record<string, string>> = {
  api: "names the API, which is one thing, and calls an operation of it",
  branding: "a mass noun: a project has branding, not brandings",
  logins: "named in the plural already: `login` signs the CLI in",
  settings: "named in the plural already",
};

/**
 * Every command the CLI runs: the hand-written ones, then the generated
 * resource commands. A command names its noun in the singular
 * (`zitadel user list`), and answers to the plural as well.
 */
export const COMMANDS: Record<string, typeof Command> = answeringToPlurals(
  {
    ...WORKFLOW_COMMANDS,
    ...RESOURCE_COMMANDS,
  },
  new Set(Object.keys(NO_PLURAL)),
);

declare module "@/lib/suggestion" {
  /**
   * Every command a run can suggest, read from the command table itself, so a
   * command is suggestible the moment it is in the table and there is nothing
   * else to keep in step with it.
   */
  interface NextTable extends CommandTable {}
}

/**
 * The hand-written commands, then the generated resource commands a
 * hand-written one does not stand in for (`release create`).
 */
type CommandTable = typeof WORKFLOW_COMMANDS & Omit<ResourceTable, keyof typeof WORKFLOW_COMMANDS>;
