import type { Metadata } from "next";
import og from "./og.jpg";

/**
 * A page's title, description and share card. The share image is the front
 * page's (layout.tsx): a page's openGraph replaces the layout's whole.
 */
export function pageMetadata(title: string, description: string): Metadata {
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
