import { links } from "./links";
import { FEATURE_GROUPS, FEATURES, featurePath } from "./platform";
import { PlannedTag } from "./sections";

/**
 * Every feature (platform.ts) at a glance: a column per Platform group from
 * a laptop up, two on a tablet, one on a phone. Each feature is its name,
 * tagged Planned where it is not built, over its title, and the whole entry
 * links its page. Nothing is behind a tab, so a reader looking for one
 * feature finds it without a click. Under the columns, the way to the table
 * of what is available today, row by row (choose-version).
 */
export function Capabilities() {
  return (
    <div className="flex flex-col gap-10">
      <div className="grid gap-x-10 gap-y-12 sm:grid-cols-2 lg:grid-cols-4">
        {FEATURE_GROUPS.map((group) => (
          <section key={group} aria-labelledby={`features-${group}`}>
            <h3
              id={`features-${group}`}
              className="border-border-primary border-b pb-3 font-mono text-text-muted text-xs leading-4"
            >
              {group}
            </h3>
            <ul>
              {FEATURES.filter((feature) => feature.group === group).map((feature) => (
                <li key={feature.slug} className="border-border-primary border-b">
                  <a href={featurePath(feature.slug)} className="group flex flex-col gap-1 py-4">
                    <span className="flex items-center gap-2 font-medium text-text-primary leading-6">
                      {feature.name}
                      {feature.status === "planned" && <PlannedTag />}
                      <svg
                        aria-hidden="true"
                        viewBox="0 0 16 16"
                        fill="none"
                        className="ml-auto size-3.5 text-text-muted opacity-0 transition group-hover:translate-x-0.5 group-hover:opacity-100 group-focus-visible:opacity-100"
                      >
                        <path
                          d="M3 8h10M9 4l4 4-4 4"
                          stroke="currentColor"
                          strokeWidth="1.5"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                        />
                      </svg>
                    </span>
                    <span className="text-pretty text-sm text-text-secondary leading-6 transition-colors group-hover:text-text-primary">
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
