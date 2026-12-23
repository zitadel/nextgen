import cf from "cloudfront";

// Written by `nextgen-router cells-cloudfront` from deploy/cells/urlmap.json:
// the same rules Google's load balancer and the local router run. A rule is
// [backend, status, matches, cells]; a match is [kind, path, headers, query].
// In a rule with cells, {} stands for each cell's id in turn.
const REMOVE = __REMOVE__;
const DEFAULT = __DEFAULT__;
const RULES = __RULES__;

function template(pattern, path) {
  const want = pattern.split("/");
  const got = path.split("/");
  const rest = want[want.length - 1] === "**";
  const n = rest ? want.length - 1 : want.length;
  if (rest ? got.length < want.length : got.length !== n) return false;
  for (let i = 0; i < n; i++) {
    if (want[i] === "*" ? got[i] === "" : want[i] !== got[i]) return false;
  }
  return true;
}

function value(field, op, want) {
  if (op === "present") return field !== undefined;
  if (field === undefined) return false;
  const got = field.multiValue ? field.multiValue[0].value : field.value;
  return op === "prefix" ? got.startsWith(want) : got === want;
}

function matches(match, request, cell) {
  const fill = (s) => (cell ? s.replace("{}", cell) : s);
  const path = fill(match[1]);
  if (match[0] === "full" && request.uri !== path) return false;
  if (match[0] === "prefix" && !request.uri.startsWith(path)) return false;
  if (match[0] === "template" && !template(path, request.uri)) return false;
  for (let i = 0; i < match[2].length; i++) {
    const h = match[2][i];
    const field = h[0] === ":method" ? { value: request.method } : request.headers[h[0]];
    if (!value(field, h[1], fill(h[2]))) return false;
  }
  for (let i = 0; i < match[3].length; i++) {
    const q = match[3][i];
    if (!value(request.querystring[q[0]], q[1], fill(q[2]))) return false;
  }
  return true;
}

function decide(request) {
  for (let i = 0; i < RULES.length; i++) {
    const cells = RULES[i][3];
    for (let c = 0; c < cells.length; c++) {
      for (let m = 0; m < RULES[i][2].length; m++) {
        if (matches(RULES[i][2][m], request, cells[c])) {
          return { origin: RULES[i][0].replace("{}", cells[c]), status: RULES[i][1] };
        }
      }
    }
  }
  return { origin: DEFAULT, status: 0 };
}

function handler(event) {
  const request = event.request;
  const to = decide(request);
  if (to.status) return { statusCode: to.status };
  for (let i = 0; i < REMOVE.length; i++) delete request.headers[REMOVE[i]];
  cf.selectRequestOriginById(to.origin);
  return request;
}
