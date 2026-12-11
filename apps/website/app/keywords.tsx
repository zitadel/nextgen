import { featurePath } from "./platform";
import { keyword, SEARCHED } from "./zitadel-does";

// The front page's keywords (zitadel-does.ts' chips): the words a developer
// searches for, ID-JAG, OIDC, FGA, set as small pills in code type, as the
// founder asked for in place of a paragraph per part (2026-12-11). A
// keyword whose part has a platform page links there; a planned one has a
// dashed edge and says so.

const PILL =
  "inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-1 font-mono text-[0.6875rem] leading-4";

/**
 * One keyword as a pill: a link where its part has a page, brighter where
 * it is a most-searched word, dashed where it is planned.
 */
export function Keyword({ name }: { name: string }) {
  const { part } = keyword(name);
  if (part.planned) {
    return (
      <span className={`${PILL} border-border-secondary border-dashed text-text-muted`}>
        {name}
        <span className="font-sans font-semibold text-[0.5625rem] uppercase tracking-[0.06em]">
          Planned
        </span>
      </span>
    );
  }
  const ink = SEARCHED.has(name)
    ? "border-border-secondary bg-tint/[0.08] font-medium text-text-primary"
    : "border-window-border bg-window text-text-secondary";
  if (part.page) {
    return (
      <a
        href={featurePath(part.page)}
        className={`${PILL} ${ink} transition-colors hover:border-text-muted hover:text-text-primary`}
      >
        {name}
      </a>
    );
  }
  return <span className={`${PILL} ${ink}`}>{name}</span>;
}

/** Keywords in a row that wraps, as a list. */
export function Keywords({
  names,
  label,
  className = "",
}: {
  names: readonly string[];
  label: string;
  className?: string;
}) {
  return (
    <ul aria-label={label} className={`flex flex-wrap gap-1.5 ${className}`}>
      {names.map((name) => (
        <li key={name} className="flex">
          <Keyword name={name} />
        </li>
      ))}
    </ul>
  );
}
