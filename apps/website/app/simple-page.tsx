import type { Metadata } from "next";
import type { ReactNode } from "react";
import og from "./og.jpg";
import { SiteFooter } from "./site-footer";
import { SiteHeader } from "./site-header";

// The frame of a plain page (contact, about, blog, legal): the header, a
// column with its heading and lead, its parts, and the footer. A part whose
// content isn't written yet is a Placeholder, marked so nobody takes it for
// the page's final word.

export const LINK =
  "text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:decoration-text-primary";

/** A plain page's metadata, with the front page's share image. */
export function simpleMetadata(title: string, description: string): Metadata {
  return {
    title,
    description,
    openGraph: {
      type: "website",
      siteName: "Zitadel",
      title,
      description,
      images: [{ url: og.src, width: og.width, height: og.height, alt: "Zitadel" }],
    },
    twitter: { card: "summary_large_image", title, description, images: [og.src] },
  };
}

export function SimplePage({
  title,
  lead,
  wide = false,
  children,
}: {
  title: string;
  lead?: ReactNode;
  wide?: boolean;
  children?: ReactNode;
}) {
  return (
    <>
      <SiteHeader />
      <main className="px-6 pt-12 pb-20 md:pt-20 md:pb-28">
        <div className={`mx-auto ${wide ? "max-w-6xl" : "max-w-3xl"}`}>
          <h1 className="font-heading text-4xl text-text-primary leading-tight tracking-[-0.025em] md:text-5xl">
            {title}
          </h1>
          {lead && (
            <p className="mt-4 max-w-3xl text-base text-text-secondary leading-7 md:text-lg md:leading-8">
              {lead}
            </p>
          )}
          {children}
        </div>
      </main>
      <SiteFooter />
    </>
  );
}

/** Content still to come: a dashed box under a quiet Placeholder label. */
export function Placeholder({
  children,
  className = "",
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={`rounded-xl border border-window-border border-dashed px-5 py-4 text-[0.9375rem] text-text-secondary leading-6 ${className}`}
    >
      <p className="mb-1 font-mono text-text-muted text-xs uppercase tracking-[0.08em]">
        Placeholder
      </p>
      {children}
    </div>
  );
}

/** A card of a plain page's grid: a heading, a line, and its links. */
export function Card({
  title,
  children,
  links,
}: {
  title: string;
  children: ReactNode;
  links: readonly { label: string; href: string }[];
}) {
  return (
    <div className="flex flex-col gap-2 rounded-xl border border-window-border bg-tint/[0.03] p-6">
      <h2 className="font-semibold text-text-primary">{title}</h2>
      <p className="text-pretty text-sm text-text-secondary leading-6">{children}</p>
      <p className="mt-auto flex flex-wrap gap-x-4 gap-y-1 pt-2 text-sm">
        {links.map((link) => (
          <a key={link.label} href={link.href} className={LINK}>
            {link.label}
          </a>
        ))}
      </p>
    </div>
  );
}
