import type { CustomDomain } from "@/lib/backend";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { type Fact, section, type Summary } from "@/lib/ui";

/**
 * What a verified domain is good for: where the login page and the OAuth
 * issuer are on it, or that its server serves no logins on custom domains.
 *
 * @param domain - The verified domain.
 * @returns The facts and lines the command ends on.
 */
export function servedAt(domain: CustomDomain): Pick<Summary, "sections" | "lines"> {
  if (domain.login_url === null) {
    return {
      sections: [],
      lines: ["The server serves no logins on custom domains: its domains.hosted_login is off"],
    };
  }
  const facts: Fact[] = [["Login page", escapeControlCharacters(domain.login_url)]];
  if (domain.issuer !== null) {
    facts.push(["OAuth issuer", escapeControlCharacters(domain.issuer)]);
  }
  return { sections: [section(undefined, ...facts)] };
}
