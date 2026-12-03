import { notFound } from "next/navigation";
import { LINK, Placeholder, SimplePage, simpleMetadata } from "../../simple-page";
import { LEGAL } from "../documents";

export const dynamicParams = false;

export function generateStaticParams() {
  return LEGAL.map(({ slug }) => ({ slug }));
}

export async function generateMetadata({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const title = LEGAL.find((entry) => entry.slug === slug)?.title ?? "Legal";
  return simpleMetadata(`${title} — Zitadel`, `Zitadel's ${title.toLowerCase()}.`);
}

export default async function LegalDocumentPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const doc = LEGAL.find((entry) => entry.slug === slug);
  if (!doc) notFound();
  return (
    <SimplePage title={doc.title}>
      <Placeholder className="mt-8">
        The text moves here at launch. Until then it&apos;s in Zitadel v4&apos;s docs:{" "}
        <a href={doc.current} className={LINK}>
          read the current {doc.title.toLowerCase()}
        </a>
        .
      </Placeholder>
      <p className="mt-8 text-sm">
        <a href="/legal" className={LINK}>
          All legal documents
        </a>
      </p>
    </SimplePage>
  );
}
