"use client";

import { CodeBlock, Pre } from "fumadocs-ui/components/codeblock";
import { useEffect, useId, useState } from "react";

// A ```mermaid block of a page, which remarkMdxMermaid turns into
// <Mermaid chart="…" /> (lib/source.ts): Fumadocs' Mermaid recipe, drawn in the
// browser in the console's palette. The colours are the --zl-* tokens of the
// theme <html> shows (dark on :root, light under [data-theme="light"]), read
// when the chart is drawn and again when the theme switches. The page's
// Markdown keeps the block as written, so an agent reads the source.
export function Mermaid({ chart }: { chart: string }) {
  const id = `mermaid-${useId().replaceAll(":", "")}`;
  const theme = useTheme();
  const [svg, setSvg] = useState<string>();

  useEffect(() => {
    if (theme === undefined) return;
    let current = true;
    draw(id, chart).then(
      (drawn) => current && setSvg(drawn),
      () => current && setSvg(undefined),
    );
    return () => {
      current = false;
    };
  }, [id, chart, theme]);

  // Until it is drawn (the prerendered page), or when it cannot be, the reader
  // sees the source as a code block.
  if (svg === undefined) {
    return (
      <CodeBlock>
        <Pre>{chart}</Pre>
      </CodeBlock>
    );
  }
  return (
    // Mermaid's own SVG, which it sanitizes at securityLevel "strict".
    <div
      className="my-6 flex justify-center [&_svg]:h-auto [&_svg]:max-w-full"
      dangerouslySetInnerHTML={{ __html: svg }}
    />
  );
}

// The theme <html> shows: "light" under [data-theme="light"], else "dark".
// Undefined before the page has hydrated.
function useTheme() {
  const [theme, setTheme] = useState<string>();
  useEffect(() => {
    const root = document.documentElement;
    const read = () => setTheme(root.dataset.theme === "light" ? "light" : "dark");
    read();
    const observer = new MutationObserver(read);
    observer.observe(root, { attributes: true, attributeFilter: ["data-theme"] });
    return () => observer.disconnect();
  }, []);
  return theme;
}

async function draw(id: string, chart: string) {
  const { default: mermaid } = await import("mermaid");
  const style = getComputedStyle(document.documentElement);
  const token = (name: string) => style.getPropertyValue(`--zl-${name}`).trim();
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: "strict",
    theme: "base",
    fontFamily: getComputedStyle(document.body).fontFamily,
    themeVariables: {
      darkMode: document.documentElement.dataset.theme !== "light",
      background: token("background"),
      primaryColor: token("card"),
      primaryTextColor: token("foreground"),
      primaryBorderColor: token("border"),
      secondaryColor: token("muted"),
      secondaryTextColor: token("foreground"),
      secondaryBorderColor: token("border"),
      tertiaryColor: token("secondary"),
      tertiaryTextColor: token("foreground"),
      tertiaryBorderColor: token("border"),
      lineColor: token("muted-foreground"),
      textColor: token("foreground"),
      noteBkgColor: token("muted"),
      noteTextColor: token("foreground"),
      noteBorderColor: token("border"),
      actorBkg: token("card"),
      actorBorder: token("border"),
      actorTextColor: token("foreground"),
      signalColor: token("muted-foreground"),
      signalTextColor: token("foreground"),
      labelBoxBkgColor: token("card"),
      labelBoxBorderColor: token("border"),
      labelTextColor: token("foreground"),
      loopTextColor: token("foreground"),
      activationBkgColor: token("muted"),
      activationBorderColor: token("border"),
      edgeLabelBackground: token("background"),
    },
  });
  const { svg } = await mermaid.render(id, chart);
  return svg;
}
