import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { IdText } from "@/components/id-text";
import { MONO_VALUE, SECONDARY_LINK } from "@/components/typography";
import { DETAIL_VALUE, DetailRow, DetailRows } from "@/components/detail-page";
import { Badge } from "@/components/ui/badge";
import { formatDate, formatDateTime } from "@/lib/date";
import type { IdpConnection, UserIdentityLink } from "@/features/authentication/model";

/**
 * How the user signs in besides their passkeys, which have a card of their
 * own: their password and each linked provider account.
 */
export function UserAuthentication({
  passwordSetAt,
  identityLinks,
  idps,
}: {
  /** `null`: the user has no password; `undefined`: it could not be read. */
  passwordSetAt: string | null | undefined;
  identityLinks: UserIdentityLink[] | undefined;
  idps: IdpConnection[] | null;
}) {
  return (
    <AuthenticationRows
      rows={[
        { key: "password", label: "Password", value: <PasswordState setAt={passwordSetAt} /> },
        ...identityLinkRows(identityLinks, idps),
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
