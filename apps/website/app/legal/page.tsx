import { LINK, Placeholder, SimplePage, simpleMetadata } from "../simple-page";
import { LEGAL, LEGAL_GROUPS, legalPath } from "./documents";

export const metadata = simpleMetadata(
  "Legal — Zitadel",
  "Zitadel's terms, privacy policy, sub-processors, service descriptions and policies.",
);

export default function LegalPage() {
  return (
    <SimplePage
      title="Legal"
      lead="Zitadel's agreements, privacy, service descriptions and policies, in one place."
    >
      <Placeholder className="mt-8">
        The documents move here from Zitadel v4&apos;s docs at launch, at these addresses. Each page
        links its current text until then. A legal notice (Impressum) belongs here too.
      </Placeholder>
      <div className="mt-12 grid gap-10 sm:grid-cols-2">
        {LEGAL_GROUPS.map((group) => (
          <section key={group} aria-labelledby={`legal-${group}`}>
            <h2 id={`legal-${group}`} className="font-mono text-text-muted text-xs leading-4">
              {group}
            </h2>
            <ul className="mt-3 flex flex-col gap-2 text-base">
              {LEGAL.filter((doc) => doc.group === group).map((doc) => (
                <li key={doc.slug}>
                  <a href={legalPath(doc.slug)} className={LINK}>
                    {doc.title}
                  </a>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </div>
    </SimplePage>
  );
}
