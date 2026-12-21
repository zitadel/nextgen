import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { consentTexts } from "@/features/sign-in/consent-texts";
import { signInTexts } from "@/features/sign-in/sign-in-texts";

import { SignInScreen } from "./sign-in-screen";

const received = vi.hoisted(() => ({ locales: undefined as unknown, className: "" }));

vi.mock("@zitadel/sdk-react", () => ({
  ZitadelLogin: (props: { locales?: unknown; className?: string }) => {
    received.locales = props.locales;
    received.className = props.className ?? "";
    return <div data-testid="zitadel-login" />;
  },
}));

vi.mock("@/features/sign-in/use-console-project", () => ({
  useConsoleProject: () => ({ projectId: "proj_console", proxyPath: "/api/v1" }),
}));

describe("SignInScreen", () => {
  it("draws the logo over the widget and leaves the heading to the card", () => {
    render(<SignInScreen purpose="login" />);

    expect(screen.getByRole("img", { name: "Zitadel" })).toBeInTheDocument();
    expect(screen.queryByRole("heading")).not.toBeInTheDocument();
    expect(received.locales).toBe(signInTexts);
    expect(received.className).toContain("part(attribution)");
  });

  it("shows a message in the logo's place over the widget as it comes", () => {
    render(
      <SignInScreen
        purpose="login"
        message={{ title: "Sign in to Zitadel", description: "An app is asking." }}
      />,
    );

    expect(screen.getByRole("heading", { level: 1, name: "Sign in to Zitadel" })).toBeVisible();
    expect(screen.getByText("An app is asking.")).toBeInTheDocument();
    expect(screen.queryByRole("img", { name: "Zitadel" })).not.toBeInTheDocument();
    // The card there names the app that asks, in the line this screen's own texts blank.
    expect(received.locales).toBe(consentTexts);
    expect(received.className).toBe("");
  });
});
