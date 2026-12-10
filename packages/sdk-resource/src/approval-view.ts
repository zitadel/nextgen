/**
 * The approval view (MCP Apps, SEP-1865): the page a host renders beside the result of a tool
 * whose call waits for a person's approval. One self-contained HTML file: it loads nothing and
 * reaches no origin, its data comes from the tool result and from the status tool, through the
 * host.
 *
 * It never approves. A passkey does not run inside a view, so Approve opens Zitadel's approval
 * page in the person's browser, and the view follows the decision until it is granted, then
 * tells the agent to call the tool again. Every value from the decision is put on the page as
 * text, never as markup.
 *
 * The script avoids template literals, so the page can sit in this one.
 */

/**
 * The view's resource URI.
 */
export const approvalViewUri = "ui://zitadel/approval";

/**
 * The status tool the view reads the decision through; only a view may call it.
 */
export const approvalStatusTool = "zitadel_approval_status";

/**
 * The media type of an MCP Apps view.
 */
export const viewMimeType = "text/html;profile=mcp-app";

/**
 * The page.
 */
export const approvalViewHtml = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Approval</title>
<style>
:root {
  color-scheme: light dark;
  --fg: var(--color-text-primary, light-dark(#1a1a19, #f5f5f4));
  --fg2: var(--color-text-secondary, light-dark(#5f5e5a, #b4b2a9));
  --bg2: var(--color-background-secondary, light-dark(#f5f5f4, #2a2a28));
  --line: var(--color-border-primary, light-dark(#e5e4df, #3d3d3a));
  --ok: var(--color-text-success, light-dark(#1a7f37, #57ab5a));
  --warn: var(--color-text-warning, light-dark(#9a6700, #c69026));
  --bad: var(--color-text-danger, light-dark(#cf222e, #e5534b));
}
:root[data-theme="light"] { color-scheme: light; }
:root[data-theme="dark"] { color-scheme: dark; }
html, body { margin: 0; background: transparent; }
body { font-family: var(--font-sans, system-ui, sans-serif); font-size: 14px; line-height: 1.45; color: var(--fg); padding: 12px 14px; }
h1 { font-size: 16px; margin: 0 0 4px; overflow-wrap: anywhere; }
.muted { color: var(--fg2); }
dl { display: grid; grid-template-columns: max-content 1fr; gap: 3px 12px; margin: 10px 0; }
dt { color: var(--fg2); }
dd { margin: 0; overflow-wrap: anywhere; }
.row { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; margin-top: 10px; }
.badge { font-size: 11px; padding: 1px 7px; border-radius: 999px; background: var(--bg2); border: 1px solid var(--line); color: var(--fg2); }
.badge.ok { color: var(--ok); } .badge.warn { color: var(--warn); } .badge.bad { color: var(--bad); }
button { font: inherit; font-size: 13px; padding: 5px 12px; border-radius: 8px; border: 1px solid var(--line); background: var(--bg2); color: var(--fg); cursor: pointer; }
button:disabled { opacity: .6; cursor: default; }
</style>
</head>
<body>
<main id="root"><p class="muted">Waiting for the answer…</p></main>
<script>
"use strict";
var pending = new Map();
var handlers = new Map();
var nextId = 1;
var context = {};
var approval = null;
var polling = 0; // the pending check's timer, 0 when none
var told = false;

function post(message) { window.parent.postMessage(message, "*"); }
window.addEventListener("message", function (event) {
  if (event.source !== window.parent) return;
  var message = event.data;
  if (!message || message.jsonrpc !== "2.0") return;
  if (message.method === undefined) {
    var waiting = pending.get(message.id);
    if (waiting) {
      pending.delete(message.id);
      if (message.error) waiting.reject(new Error(message.error.message || "the host refused"));
      else waiting.resolve(message.result);
    }
    return;
  }
  if (message.id !== undefined) {
    if (message.method === "ui/resource-teardown" || message.method === "ping") post({ jsonrpc: "2.0", id: message.id, result: {} });
    else post({ jsonrpc: "2.0", id: message.id, error: { code: -32601, message: "not offered by this view" } });
    return;
  }
  var handler = handlers.get(message.method);
  if (handler) handler(message.params || {});
});
function request(method, params) {
  return new Promise(function (resolve, reject) {
    var id = nextId++;
    pending.set(id, { resolve: resolve, reject: reject });
    post({ jsonrpc: "2.0", id: id, method: method, params: params });
  });
}
function notify(method, params) { post({ jsonrpc: "2.0", method: method, params: params }); }
function applyContext(changed) {
  context = Object.assign({}, context, changed);
  var variables = (context.styles && context.styles.variables) || {};
  Object.keys(variables).forEach(function (name) {
    if (name.indexOf("--") === 0 && typeof variables[name] === "string") document.documentElement.style.setProperty(name, variables[name]);
  });
  if (context.theme) document.documentElement.dataset.theme = context.theme;
}

// h builds an element; a string child is a text node, never markup.
function h(tag, className) {
  var element = document.createElement(tag);
  if (className) element.className = className;
  for (var i = 2; i < arguments.length; i++) {
    var child = arguments[i];
    if (child === undefined || child === null || child === false || child === "") continue;
    element.append(child instanceof Node ? child : document.createTextNode(String(child)));
  }
  return element;
}
function show() {
  var nodes = Array.prototype.slice.call(arguments).filter(function (node) { return node; });
  document.getElementById("root").replaceChildren.apply(document.getElementById("root"), nodes);
}
function when(iso) {
  var date = new Date(iso);
  if (!iso || isNaN(date.getTime())) return "";
  try {
    return date.toLocaleString(context.locale || undefined, { dateStyle: "medium", timeStyle: "short", timeZone: context.timeZone || undefined });
  } catch (error) {
    return date.toISOString();
  }
}
function toolName() {
  return (context.toolInfo && context.toolInfo.tool && context.toolInfo.tool.name) || "the tool";
}

var words = {
  pending: ["waits for approval", "warn"],
  allowed: ["approved", "ok"],
  succeeded: ["approved and done", "ok"],
  declined: ["declined", "bad"],
  expired: ["expired", "bad"],
  denied: ["denied", "bad"],
  declined: ["declined", "bad"],
  failed: ["approved, then failed", "bad"],
  unknown: ["approved", "ok"]
};

function render() {
  var a = approval;
  var status = words[a.status] || [a.status, ""];
  var facts = h("dl", "");
  Object.keys(a.context || {}).forEach(function (key) {
    facts.append(h("dt", "", key), h("dd", "", String(a.context[key])));
  });
  var counted = a.required ? (a.given || 0) + " of " + a.required + " approved" : "";
  var row = h("div", "row");
  if (a.status === "pending") {
    var approve = h("button", "", "Open approval page");
    approve.addEventListener("click", function () {
      request("ui/open-link", { url: a.url }).catch(function (error) { approve.textContent = "Open " + a.url; });
      follow();
    });
    if (/^https?:\\/\\//.test(a.url || "")) row.append(approve);
    row.append(h("span", "muted", "An approver for this service approves it on Zitadel's page, with a passkey or their company's sign-in. The person it acts for cannot approve it."));
  }
  show(
    h("h1", "", a.action || "An action", " ", h("span", "badge " + status[1], status[0])),
    h("div", "muted", a.rule ? "Rule " + a.rule : "", a.rule && counted ? " · " : "", counted, a.status === "pending" && a.expires_at ? " · until " + when(a.expires_at) : ""),
    facts.childElementCount ? facts : null,
    row
  );
}

// follow watches the decision until it is answered or lapses, then tells the
// agent in the chat, so the person need not: once allowed, to call the tool
// again with the decision id (it runs once); otherwise, not to retry. It asks
// every 3 seconds for the first two minutes, then every 15 seconds, and stops
// when the approval expires (or after a day, if it names no expiry).
function follow() {
  if (polling) return;
  var started = Date.now();
  var until = Date.parse(approval.expires_at || "") || started + 24 * 3600 * 1000;
  function next() {
    var now = Date.now();
    if (now > until + 60000) { polling = 0; return; }
    polling = setTimeout(check, now - started < 120000 ? 3000 : 15000);
  }
  function check() {
    request("tools/call", { name: "${approvalStatusTool}", arguments: { decision_id: approval.decision_id } }).then(function (result) {
      var state = result && result.structuredContent;
      if (!state || result.isError) return next();
      approval.status = state.status;
      if (state.given !== undefined) approval.given = state.given;
      if (state.required !== undefined) approval.required = state.required;
      render();
      if (state.status === "pending") return next();
      polling = 0;
      tell(state.status);
    }).catch(next);
  }
  next();
}

// tell says the outcome in the chat once. An action that already ran
// (succeeded, failed) needs nothing more from the agent.
function tell(status) {
  if (told || status === "succeeded" || status === "failed") return;
  told = true;
  var action = approval.action || "the action";
  var tool = toolName();
  var again = tool === "the tool" ? "Call the tool that asked for it again" : "Call " + tool + " again";
  var text = status === "allowed" || status === "unknown"
    ? "The approval for " + action + " was granted. " + again + " with decision_id " + approval.decision_id + "; it runs once."
    : "The approval for " + action + " was " + (status === "expired" ? "not given in time" : "declined") + ". Do not retry it; tell me what happened.";
  request("ui/message", { role: "user", content: [{ type: "text", text: text }] }).catch(function () {});
}

handlers.set("ui/notifications/host-context-changed", applyContext);
handlers.set("ui/notifications/tool-result", function (result) {
  var data = result && result.structuredContent;
  if (data && data.approval && data.approval.decision_id) {
    approval = data.approval;
    render();
    if (approval.status === "pending") follow();
    return;
  }
  var text = ((result && result.content) || []).filter(function (block) { return block.type === "text"; }).map(function (block) { return block.text; }).join("\\n");
  show(h("p", result && result.isError ? "" : "muted", text || "Nothing waits for approval."));
});

request("ui/initialize", { appInfo: { name: "zitadel-approval", version: "1" }, appCapabilities: { availableDisplayModes: ["inline"] }, protocolVersion: "2026-01-26" }).then(function (answer) {
  applyContext((answer && answer.hostContext) || {});
  notify("ui/notifications/initialized", {});
  var reported = "";
  new ResizeObserver(function () {
    var size = { width: document.documentElement.scrollWidth, height: Math.ceil(document.body.getBoundingClientRect().height) };
    if (size.width + "x" + size.height !== reported) {
      reported = size.width + "x" + size.height;
      notify("ui/notifications/size-changed", size);
    }
  }).observe(document.body);
});
</script>
</body>
</html>
`;
