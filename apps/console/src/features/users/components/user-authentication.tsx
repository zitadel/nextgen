import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { IdText } from "@/components/id-text";
import { MONO_VALUE, SECONDARY_LINK } from "@/components/typography";
import { DETAIL_VALUE, DetailRow, DetailRows } from "@/components/detail-page";
import { Badge } from "@/components/ui/badge";
import type { IdpConnection, UserIdentityLink } from "@/features/authentication/model";
import type { Invitation } from "@/features/invitations/model";
import { formatDate, formatDateTime } from "@/lib/date";
import { hasNoSignInMethod } from "../model";
import { UserActivationInvite } from "./user-activation-invite";

/**
 * How the user signs in besides their passkeys, which have a card of their
 * own: their password and each linked provider account. When they have no
 * durable sign-in method yet, an activation invite can be minted here.
 */
export function UserAuthentication({
  projectId,
  projectName,
  invitationLoginUrl,
  userId,
  passwordSetAt,
  passkeys,
  identityLinks,
  idps,
  pendingActivation,
  onActivationChanged,
}: {
  projectId: string;
  projectName: string;
  invitationLoginUrl: string | null | undefined;
  userId: string;
  /** `null`: the user has no password; `undefined`: it could not be read. */
  passwordSetAt: string | null | undefined;
  passkeys: unknown[] | undefined;
  identityLinks: UserIdentityLink[] | undefined;
  idps: IdpConnection[] | null;
  pendingActivation: Invitation | undefined;
  onActivationChanged: () => void | Promise<void>;
}) {
  const offerActivation = hasNoSignInMethod({ passwordSetAt, passkeys, identityLinks });
  return (
    <AuthenticationRows
      rows={[
        { key: "password", label: "Password", value: <PasswordState setAt={passwordSetAt} /> },
        ...identityLinkRows(identityLinks, idps),
        ...(offerActivation
          ? [
              {
                key: "activation-invite",
                label: "Activation invite",
                value: (
                  <UserActivationInvite
                    projectId={projectId}
                    projectName={projectName}
                    invitationLoginUrl={invitationLoginUrl}
                    userId={userId}
                    pending={pendingActivation}
                    onChanged={onActivationChanged}
                  />
                ),
              },
            ]
          : []),
      ]}
    />
  );
}

interface AuthenticationRow {
  key: string;
  label: ReactNode;
  value: ReactNode;
}

/** The Authentication card's rows: each method's label on the rail, its state beside it. */
function AuthenticationRows({ rows }: { rows: AuthenticationRow[] }) {
  return (
    <DetailRows as="ul">
      {rows.map((row) => (
        <DetailRow key={row.key} label={<span className="min-w-0 truncate">{row.label}</span>}>
          <span className={DETAIL_VALUE}>{row.value}</span>
        </DetailRow>
      ))}
    </DetailRows>
  );
}

/**
 * Whether the user has a password, as a badge, and when it was set. The API
 * records when it was set, not when it was last checked.
 */
function PasswordState({ setAt }: { setAt: string | null | undefined }) {
  if (setAt === undefined) return "Could not be loaded";
  return (
    <span className="flex flex-wrap items-center gap-x-2">
      <Badge variant="secondary">{setAt === null ? "Not set" : "Set"}</Badge>
      {setAt !== null && <time dateTime={setAt}>{formatDateTime(setAt)}</time>}
    </span>
  );
}

/**
 * One row per provider account linked to the user. A link is written when a
 * sign-in through the connection resolves to this user, so these are the
 * providers the user actually signs in with — not the ones the schema merely
 * allows.
 */
function identityLinkRows(
  links: UserIdentityLink[] | undefined,
  idps: IdpConnection[] | null,
): AuthenticationRow[] {
  if (!links?.length) {
    return [
      {
        key: "connections",
        label: "Connections",
        value: links ? "None linked" : "Could not be loaded",
      },
    ];
  }
  const byId = new Map((idps ?? []).map((idp) => [idp.id, idp]));
  return links.map((link) => {
    const idp = byId.get(link.connection_id);
    return {
      key: link.id,
      label: idp ? (
        <Link
          to="/authentication/connections/$connectionId"
          params={{ connectionId: idp.id }}
          className={SECONDARY_LINK}
        >
          {idp.definition.display_name}
        </Link>
      ) : (
        // The connection list may be refused (`connection.read`); the id is still
        // the honest name for it.
        <IdText id={link.connection_id} title={link.connection_id} className={MONO_VALUE} />
      ),
      value: `Linked ${formatDate(link.created_at)}`,
    };
  });
}
