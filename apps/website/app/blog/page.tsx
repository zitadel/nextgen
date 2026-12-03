import { links } from "../links";
import { LINK, Placeholder, SimplePage, simpleMetadata } from "../simple-page";

export const metadata = simpleMetadata(
  "Blog — Zitadel",
  "What the Zitadel team builds and why: releases, guides and how auth works.",
);

// The blog moves here from the v4 website at launch, every post at its
// address, so search and old links keep working. Until then this page is a
// placeholder for where it will stand.
const POSTS = [
  { kind: "Release", title: "A post about what shipped" },
  { kind: "Guide", title: "A post that shows how to do something" },
  { kind: "Behind the build", title: "A post about why we built it this way" },
];

export default function BlogPage() {
  return (
    <SimplePage
      title="Blog"
      lead="What we build and why: releases, guides and how auth works."
      wide
    >
      <Placeholder className="mt-10 max-w-3xl">
        Every post moves here from zitadel.com/blog at launch, at the same address. Until then,{" "}
        <a href={links.currentBlog} className={LINK}>
          read the blog where it is today
        </a>
        , or follow what ships in the{" "}
        <a href={links.changelog} className={LINK}>
          changelog
        </a>
        .
      </Placeholder>
      <ul className="mt-12 grid gap-4 md:grid-cols-3">
        {POSTS.map((post) => (
          <li
            key={post.title}
            className="flex flex-col gap-3 rounded-xl border border-window-border border-dashed p-6"
          >
            <p className="font-mono text-text-muted text-xs">{post.kind}</p>
            <p className="font-heading text-text-secondary text-xl leading-snug">{post.title}</p>
          </li>
        ))}
      </ul>
    </SimplePage>
  );
}
