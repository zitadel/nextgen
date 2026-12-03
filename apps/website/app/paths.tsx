import { links } from "./links";

// Alternative, not proposed: one quiet row under the hero that sends each kind of
// visitor on, the June website strategy's "audience orientation". Not a gate
// and not a choice of version: a new visitor can ignore it and scroll on.
// Goes against AGENTS.md's front-page order (the hero, then How it works) on
// purpose, to test it.

const LINK =
  "text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:decoration-text-primary";

type Path = {
  who: string;
  line: string;
  links: readonly { label: string; href: string }[];
};

const PATHS: readonly Path[] = [
  {
    who: "Starting something new",
    line: "Create an account, then let your agent or the CLI set Zitadel up.",
    links: [{ label: "Start in our cloud", href: links.signUp }],
  },
  {
    who: "Already on Zitadel v4",
    line: "Your setup keeps working. Sign in where you always have.",
    links: [
      { label: "Sign in to v4", href: links.v4SignIn },
      { label: "What changes for you", href: links.forV4 },
    ],
  },
  {
    who: "Choosing for your company",
    line: "See what each version has today, or talk to the team.",
    links: [
      { label: "Choose a version", href: links.chooseVersion },
      { label: "Talk to us", href: links.contact },
    ],
  },
];

/** The row of three ways on, under the front page's hero. */
export function Paths() {
  return (
    <nav aria-label="Where to start" className="px-6 pb-16 lg:pb-24">
      <ul className="mx-auto grid max-w-6xl gap-px overflow-hidden rounded-xl border border-window-border bg-window-border md:grid-cols-3">
        {PATHS.map((path) => (
          <li key={path.who} className="flex flex-col gap-2 bg-background p-6">
            <h2 className="font-semibold text-sm text-text-primary">{path.who}</h2>
            <p className="text-pretty text-sm text-text-secondary leading-6">{path.line}</p>
            <p className="mt-auto flex flex-wrap gap-x-4 gap-y-1 pt-2 text-sm">
              {path.links.map((link) => (
                <a key={link.label} href={link.href} className={LINK}>
                  {link.label}
                </a>
              ))}
            </p>
          </li>
        ))}
      </ul>
    </nav>
  );
}
