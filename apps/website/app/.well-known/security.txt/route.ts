// zitadel.com's security.txt (RFC 9116). At launch this site answers
// zitadel.com, so it serves the file itself, with the same contacts and
// policies as before. Move Expires forward before it passes, at most a year
// ahead.
const SECURITY_TXT = `Contact: mailto:security@zitadel.com
Contact: https://zitadel.com/vulnerability
Expires: 2027-06-30T21:00:00.000Z
Preferred-Languages: en, de
Policy: https://trust.zitadel.com/resources?s=aw085mxrel3icmbmkphns3&name=zitadel-vulnerability-disclosure-policy
Policy: https://github.com/zitadel/zitadel/blob/main/SECURITY.md
`;

export const dynamic = "force-static";

export function GET() {
  return new Response(SECURITY_TXT, { headers: { "content-type": "text/plain; charset=utf-8" } });
}
