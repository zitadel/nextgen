import type { Metadata } from "next";
import type { ReactNode } from "react";

export const metadata: Metadata = {
  title: "Shop",
  description: "The sample product of Zitadel's agent-native MVP",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body
        style={{ margin: 0, fontFamily: "sans-serif", background: "#f3f4f6", color: "#111827" }}
      >
        {children}
      </body>
    </html>
  );
}
