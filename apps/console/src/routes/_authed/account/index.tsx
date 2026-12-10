import { createFileRoute, useRouter } from "@tanstack/react-router";
import { DETAIL_CARD, DETAIL_TITLE } from "@/components/detail-page";
import { Page, SettingsColumn } from "@/components/layout";
import { SettingsCard, SettingsSection } from "@/components/settings-card";
import {
  IdentityLinks,
  MethodNote,
  Passkeys,
} from "@/features/authentication/components/sign-in-methods";
import { PAGE_TITLE_ROW } from "@/components/typography";
import { Card } from "@/components/ui/card";
import { Field, FieldContent, FieldDescription, FieldTitle } from "@/components/ui/field";
import { Separator } from "@/components/ui/separator";
import { UserAvatar, avatarSeed } from "@/components/user-avatar";
import { api } from "@/api/zitadel";
import { consoleSessionProject } from "@/auth/session";
import { fetchAllIdps, fetchMyIdentityLinks } from "@/features/authentication/api";
import { fetchMyPasskeys, fetchMyPasswordSetAt } from "@/features/authentication/api";
import { fetchMyConsents, fetchMyPersonalAccessTokens } from "@/features/consents/api";
import { ConnectedApps, DisconnectAllApps } from "@/features/consents/components/connected-apps";
import { passwordState } from "@/features/authentication/model";
import { field } from "@/lib/record";

// Half the card for the label, so a row's value starts at the card's midpoint.
const LABEL_HALF = "@md/field-group:min-w-px @md/field-group:flex-[1_0_0]!";
const ROW = "@md/field-group:items-center!";
// A sign-in method's heading inside the card, on the rows' 24px inset.
const METHOD_HEAD = "px-6 pt-5 text-sm font-medium text-foreground";

/**
 * Account, at `/account`: who the person is signed in as, read-only. Their
 * profile is changed by their agent over MCP (`updateMyUser`), not here.
 *
 * Under it, the person's sign-in methods, read with the session alone
 * (`/users/me/password`, `/users/me/passkeys`, `/users/me/identity_links`).
 * Read-only: setting a password or adding and removing the rest has no
 * self-service endpoint yet.
 *
 * Last, the apps and agents the person allowed to act for them
 * (`/users/me/consents`), one row per app with the personal access tokens it
 * created, each with Revoke, which ends its approvals, refresh tokens and
 * those personal access tokens.
 */
export const Route = createFileRoute("/_authed/account/")({
  staticData: { view: "none" },
  loader: async () => {
    // A failed sign-in method read costs its list, never the screen.
    const [user, passwordSetAt, passkeys, identityLinks, consents, tokens] = await Promise.all([
      api.getMyUser(consoleSessionProject()),
      // `null`: no password; `undefined`: it could not be read.
      fetchMyPasswordSetAt().catch(() => undefined),
      fetchMyPasskeys().catch(() => undefined),
      fetchMyIdentityLinks().catch(() => undefined),
      fetchMyConsents().catch(() => undefined),
      fetchMyPersonalAccessTokens().catch(() => undefined),
    ]);
    // A link names its connection by id; the connections give it a name. They
    // need `idp.read` in the person's own project, which a platform user does
    // not hold, so the id stands in when they cannot be read.
    const projectId = consoleSessionProject()?.project_id;
    const idps =
      projectId && identityLinks?.length ? await fetchAllIdps(projectId).catch(() => null) : null;
    return { user, passwordSetAt, passkeys, identityLinks, idps, consents, tokens };
  },
  component: AccountScreen,
});

function AccountScreen() {
  const { user, passwordSetAt, passkeys, identityLinks, idps, consents, tokens } =
    Route.useLoaderData();
  const router = useRouter();
  const record = user as Record<string, unknown>;
  const identifier = field(record, "identifier");

  return (
    <Page>
      <SettingsColumn>
        <div className={PAGE_TITLE_ROW}>
          <h1 className={DETAIL_TITLE}>Account</h1>
        </div>
        <SettingsSection
          title="Signed in as"
          description="Your agent changes your profile for you. What you sign in with cannot be changed here."
        >
          <SettingsCard>
            <Field orientation="responsive" className={ROW}>
              <FieldContent className={LABEL_HALF}>
                <FieldTitle>{identifier ?? field(record, "id")}</FieldTitle>
                <FieldDescription>
                  {field(record, "identifier_property") ?? "Identifier"}
                </FieldDescription>
              </FieldContent>
              <FieldContent className="items-start @md/field-group:items-end">
                <UserAvatar
                  seed={avatarSeed({ identifier, userId: field(record, "id") })}
                  className="size-10"
                />
              </FieldContent>
            </Field>
          </SettingsCard>
        </SettingsSection>

        <SettingsSection
          title="Sign-in methods"
          description="Your password, the passkeys you registered, and the identity provider accounts linked to you when you signed in with them."
        >
          <Card className={DETAIL_CARD}>
            <h3 className={METHOD_HEAD}>Password</h3>
            <MethodNote>{passwordState(passwordSetAt)}</MethodNote>
            <Separator />
            <h3 className={METHOD_HEAD}>Passkeys</h3>
            <Passkeys passkeys={passkeys} empty="You have not added a passkey." />
            <Separator />
            <h3 className={METHOD_HEAD}>Linked accounts</h3>
            <IdentityLinks
              links={identityLinks}
              idps={idps}
              empty="No identity provider account is linked to you."
              linkIdps={false}
            />
          </Card>
        </SettingsSection>

        <SettingsSection
          title="Connected apps"
          description="Apps and agents you allowed to act for you, and what you allowed each to do. Revoke one to end its access."
        >
          <Card className={DETAIL_CARD}>
            <ConnectedApps
              consents={consents}
              tokens={tokens}
              onRevoked={() => void router.invalidate()}
            />
            <Separator />
            <DisconnectAllApps onRevoked={() => void router.invalidate()} />
          </Card>
        </SettingsSection>
      </SettingsColumn>
    </Page>
  );
}
