import { createFileRoute, useNavigate, useRouter } from "@tanstack/react-router";
import { User } from "lucide-react";
import { DeleteUserDialog } from "@/features/users/components/delete-user-dialog";
import {
  DETAIL_BODY,
  DETAIL_CARD,
  DETAIL_STACK,
  DetailHeader,
  DetailSection,
} from "@/components/detail-page";
import { Page } from "@/components/layout";
import { StatusBadge } from "@/components/status-badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { formatDate } from "@/lib/date";
import { fetchUserDetail } from "@/features/users/api";
import { UserAuthentication } from "@/features/users/components/user-authentication";
import { UserPasskeys } from "@/features/users/components/user-passkeys";
import { projectScopeDeps, requireProjectScope } from "@/features/projects/project-scope";
import { field } from "@/lib/record";
import {
  hasNoSignInMethod,
  userAttributes,
  userIdentity,
  userIdentitySecondary,
  userMetadata,
} from "@/features/users/model";
import { UserProfileCard } from "@/features/users/components/user-profile-card";

/**
 * User detail — the overview and authentication tabs.
 *
 * Some of the design cannot be built yet, and what is missing is *data*, not
 * markup. Rather than render labels with nothing behind them, each is left out
 * and recorded here:
 *
 *   - **Last sign-in** on the identity line: no such field anywhere on the user
 *   - **unlinking** a provider account: links are written only by a sign-in
 *
 * The design's "Project permissions" block is not pending — it has been removed
 * from the design (decisions log D6, and the log's open question on how project,
 * team and access relate).
 *
 * The open tab is in the URL (`?tab=`), so a reload or a shared link opens
 * the same one.
 */
export interface UserDetailSearch {
  /** `authentication`, or absent for the default Overview tab. */
  tab?: "authentication";
}

export const Route = createFileRoute("/_authed/users/$userId")({
  staticData: {
    view: "details",
    tabs: { param: "tab", values: ["overview", "authentication"] },
    scope: "project",
    resource: "user",
  },
  validateSearch: (search: Record<string, unknown>): UserDetailSearch =>
    search.tab === "authentication" ? { tab: "authentication" } : {},
  loaderDeps: projectScopeDeps,
  loader: ({ params, deps }) => fetchUserDetail(params.userId, requireProjectScope(deps.project)),
  component: UserDetail,
});

function UserDetail() {
  const {
    user,
    schema,
    ownRevisionId,
    latestSchemaId,
    revisions,
    passkeys,
    identityLinks,
    idps,
    passwordSetAt,
  } = Route.useLoaderData();
  const { userId } = Route.useParams();
  const router = useRouter();
  const attributes = userAttributes(user);
  // The server-resolved identity chain (ADR 058): display → identifier → id.
  const name = userIdentity(user) ?? userId;
  const secondary = userIdentitySecondary(user);
  const metadata = userMetadata(user);
  const tab = Route.useSearch({ select: (search) => search.tab ?? "overview" });
  const navigate = useNavigate({ from: Route.fullPath });

  return (
    <Page>
      {/* `User`, the sidebar's glyph for Users, as a resource's title tile. */}
      <DetailHeader
        icon={User}
        title={name}
        status={metadata.status && <StatusBadge status={metadata.status} />}
        meta={[
          // The identifier under a display name, as the design's email; a user
          // titled by the identifier has nothing to repeat here.
          { label: "Identifier", value: secondary, labelHidden: true },
          { label: "User ID", value: userId, copyable: true },
          {
            label: "Created",
            value: metadata.createdAt ? formatDate(metadata.createdAt) : undefined,
          },
        ]}
      />

      <Tabs
        value={tab}
        onValueChange={(next) =>
          void navigate({
            search: (prev) => ({ ...prev, tab: next === "authentication" ? next : undefined }),
          })
        }
        className={`${DETAIL_BODY} ${DETAIL_STACK}`}
      >
        <TabsList aria-label="User detail sections">
          <TabsTrigger value="overview">Overview</TabsTrigger>
          <TabsTrigger value="authentication">Authentication</TabsTrigger>
        </TabsList>

        {/* Kept mounted, and hidden while another tab is open, so the profile
            draft survives a look at Authentication. */}
        <TabsContent
          value="overview"
          forceMount
          hidden={tab !== "overview"}
          className={DETAIL_STACK}
        >
          <UserProfileCard
            // The route reuses this for the next user: a save's error stays with its own.
            key={userId}
            userId={userId}
            schema={schema}
            schemaId={field(user, "schema")}
            ownRevisionId={ownRevisionId}
            latestSchemaId={latestSchemaId}
            revisions={revisions}
            attributes={attributes}
            onSaved={() => router.invalidate()}
          />

          <Card className={DETAIL_CARD}>
            <CardContent className="flex flex-col gap-4 px-5 py-4.5 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex flex-col gap-4">
                <span className="text-foreground font-serif text-base leading-none">
                  Delete user
                </span>
                <span className="text-muted-foreground text-[13px] leading-[19px]">
                  Permanently removes {name}, including sessions and access grants. This can&rsquo;t
                  be undone.
                </span>
              </div>
              <DeleteUserDialog
                userId={userId}
                name={name}
                onDeleted={() => router.navigate({ to: "/users" })}
              >
                {/* `lg` for the design's 40px height; the padding stays at 10px
                    rather than `lg`'s 24px, which is what makes it 93px wide. */}
                <Button variant="destructive" size="lg" className="shrink-0 px-2.5">
                  Delete user
                </Button>
              </DeleteUserDialog>
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="authentication" className={DETAIL_STACK}>
          <DetailSection
            title="Authentication"
            description={
              hasNoSignInMethod({ passwordSetAt, passkeys, identityLinks }) &&
              "This user cannot sign in because no sign-in method is configured."
            }
          >
            <UserAuthentication
              passwordSetAt={passwordSetAt}
              identityLinks={identityLinks}
              idps={idps}
            />
          </DetailSection>
          <UserPasskeys passkeys={passkeys} />
        </TabsContent>
      </Tabs>
    </Page>
  );
}
