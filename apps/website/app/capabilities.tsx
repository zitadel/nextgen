import { links } from "./links";
import { FEATURE_GROUPS, FEATURES, featurePath } from "./platform";
import { FeatureTags } from "./sections";
import { CARD } from "./stills";

/** The arrow that shows when an entry is pointed at or focused; left out where four boxes are too narrow for it beside a name and its tag. */
function Arrow() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 16 16"
      fill="none"
      className="ml-auto size-3.5 shrink-0 text-text-muted opacity-0 lg:max-xl:hidden transition group-hover:translate-x-0.5 group-hover:opacity-100 group-focus-visible:opacity-100"
    >
      <path
        d="M3 8h10M9 4l4 4-4 4"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

/**
 * The whole platform at a glance (platform.ts): a box per group, named for
 * who it is about, four across from a laptop up, two on a tablet, one on a
 * phone, all of one height in a row. A box is the site's card (stills.tsx):
 * the group's name as its heading, then its pages as rows between
 * hairlines, each its name, tagged Planned where it is not built, over its
 * title; the whole row links the page and lights up to the box's edges.
 * Nothing is behind a tab, so a reader looking for one feature finds it
 * without a click. Under the boxes, the way to the table of what is
 * available today, row by row (choose-version).
 */
export function Capabilities() {
  return (
    <div className="flex flex-col gap-8">
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {FEATURE_GROUPS.map((group, index) => (
          <section
            key={group}
            aria-labelledby={`features-${index}`}
            className={`${CARD} flex flex-col overflow-hidden`}
          >
            <h3
              id={`features-${index}`}
              className="px-5 pt-5 pb-4 font-heading text-lg text-text-primary leading-7 tracking-[-0.01em] xl:px-6"
            >
              {group}
            </h3>
            <ul className="divide-y divide-window-border border-window-border border-t">
              {FEATURES.filter((feature) => feature.group === group).map((feature) => (
                <li key={feature.slug}>
                  <a
                    href={featurePath(feature.slug)}
                    className="group flex flex-col gap-1 px-5 py-4 transition-colors hover:bg-tint/[0.04] focus-visible:bg-tint/[0.04] xl:px-6"
                  >
                    {/* In a narrow box the Planned tag goes under the name,
                        which never breaks. */}
                    <span className="flex flex-wrap items-center gap-x-2 font-medium text-text-primary leading-6">
                      <span className="whitespace-nowrap">{feature.name}</span>
                      <FeatureTags planned={feature.status === "planned"} inV4={feature.inV4} />
                      <Arrow />
                    </span>
                    <span className="text-pretty text-sm text-text-secondary leading-6">
                      {feature.title}
                    </span>
                  </a>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </div>
      <p className="text-sm text-text-secondary leading-6">
        Looking for one thing?{" "}
        <a
          href={links.chooseVersion}
          className="text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:decoration-text-primary"
        >
          See what is available today, row by row
        </a>
        .
      </p>
    </div>
  );
}
