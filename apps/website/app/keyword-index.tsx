import { Keywords } from "./keywords";
import { CARD } from "./stills";
import { ZITADEL_DOES } from "./zitadel-does";

// Section 03's index of everything Zitadel does (zitadel-does.ts): a card
// per group, its name and one sentence over every keyword of its parts.
// Keywords, not a paragraph per part (the founder, 2026-12-11); each one
// with a page links there, and /llms.txt gives an agent the sentences.

/** A card per group, four across from a laptop up, two on a tablet. */
export function KeywordIndex() {
  return (
    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
      {ZITADEL_DOES.map((group, index) => (
        <section
          key={group.heading}
          aria-labelledby={`does-${index}`}
          className={`${CARD} flex flex-col gap-4 px-5 py-5 xl:px-6`}
        >
          <div className="flex flex-col gap-1">
            <h3
              id={`does-${index}`}
              className="font-heading text-lg text-text-primary leading-7 tracking-[-0.01em]"
            >
              {group.heading}
            </h3>
            <p className="text-pretty text-sm text-text-secondary leading-6">{group.line}</p>
          </div>
          <Keywords
            names={group.parts.flatMap((part) => part.chips ?? [part.term])}
            label={group.heading}
          />
        </section>
      ))}
    </div>
  );
}
