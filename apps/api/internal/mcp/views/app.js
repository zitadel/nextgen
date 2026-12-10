// The bridge every view shares (MCP Apps, SEP-1865): JSON-RPC over
// postMessage with the host, which proxies tools/call to this server with
// the connection's own credential. A view holds no credential and reaches
// nothing else: its CSP allows no outside origin.
//
// Project text is data that people and agents wrote. It is only ever put on
// the page as text (textContent, text nodes), never parsed as HTML.

const zitadel = (() => {
  const protocolVersion = "2026-01-26";
  const pending = new Map();
  const handlers = new Map();
  let nextId = 1;
  let context = {};

  const post = (message) => window.parent.postMessage(message, "*");

  window.addEventListener("message", (event) => {
    if (event.source !== window.parent) {
      return;
    }
    const message = event.data;
    if (!message || message.jsonrpc !== "2.0") {
      return;
    }
    if (message.method === undefined) {
      const waiting = pending.get(message.id);
      if (waiting) {
        pending.delete(message.id);
        if (message.error) {
          waiting.reject(new Error(message.error.message || "the host refused the request"));
        } else {
          waiting.resolve(message.result);
        }
      }
      return;
    }
    const handler = handlers.get(message.method);
    if (message.id === undefined) {
      if (handler) {
        handler(message.params || {});
      }
      return;
    }
    // A request from the host: teardown and ping are answered, nothing else
    // is offered.
    if (message.method === "ui/resource-teardown" || message.method === "ping") {
      post({ jsonrpc: "2.0", id: message.id, result: {} });
      return;
    }
    post({
      jsonrpc: "2.0",
      id: message.id,
      error: { code: -32601, message: "not offered by this view" },
    });
  });

  const request = (method, params) =>
    new Promise((resolve, reject) => {
      const id = nextId++;
      pending.set(id, { resolve, reject });
      post({ jsonrpc: "2.0", id, method, params });
      setTimeout(() => {
        if (pending.delete(id)) {
          reject(new Error(`${method} got no answer`));
        }
      }, 60_000);
    });

  const notify = (method, params) => post({ jsonrpc: "2.0", method, params });

  const applyContext = (changed) => {
    context = { ...context, ...changed };
    const variables = context.styles?.variables || {};
    for (const [name, value] of Object.entries(variables)) {
      if (typeof value === "string" && name.startsWith("--")) {
        document.documentElement.style.setProperty(name, value);
      }
    }
    if (context.theme) {
      document.documentElement.dataset.theme = context.theme;
    }
  };

  // The answer of a tool as data: its structuredContent, or its text read as
  // JSON. A refusal throws with the API's own words.
  const resultData = (result) => {
    if (!result) {
      return undefined;
    }
    let data = result.structuredContent;
    if (data === undefined) {
      const text = (result.content || []).find((block) => block.type === "text")?.text;
      try {
        data = text === undefined ? undefined : JSON.parse(text);
      } catch {
        data = { message: text };
      }
    }
    if (result.isError) {
      const error = data?.error;
      const message =
        (typeof error === "object" && (error?.detail || error?.message || error?.title)) ||
        data?.message ||
        "the call was refused";
      const refused = new Error(String(message));
      // The HTTP status the API answered with, so a view can tell a role it
      // lacks (403) from a failure.
      refused.status = data?.status;
      throw refused;
    }
    return data;
  };

  return {
    /** Calls a read tool of this server through the host. */
    async call(name, args) {
      return resultData(await request("tools/call", { name, arguments: args }));
    },
    resultData,
    /** Opens a URL in the person's browser. */
    openLink: (url) => request("ui/open-link", { url }),
    /** Puts a message in the chat as the person's own, which the agent answers. */
    say: (text) => request("ui/message", { role: "user", content: [{ type: "text", text }] }),
    on(method, handler) {
      handlers.set(method, handler);
    },
    context: () => context,
    /** The handshake: register handlers first, since the host sends the tool's input right after. */
    async start(name) {
      handlers.set("ui/notifications/host-context-changed", applyContext);
      const answer = await request("ui/initialize", {
        appInfo: { name: `zitadel-${name}`, version: "1" },
        appCapabilities: { availableDisplayModes: ["inline"] },
        protocolVersion,
      });
      applyContext(answer?.hostContext || {});
      notify("ui/notifications/initialized", {});
      let reported = "";
      // The content's own height, not the frame's: a host sizes the frame by it.
      new ResizeObserver(() => {
        const size = {
          width: document.documentElement.scrollWidth,
          height: Math.ceil(document.body.getBoundingClientRect().height),
        };
        const key = `${size.width}x${size.height}`;
        if (key !== reported) {
          reported = key;
          notify("ui/notifications/size-changed", size);
        }
      }).observe(document.body);
    },
  };
})();

// h builds an element. A string or number child is a text node, never markup.
function h(tag, props, ...children) {
  const element = document.createElement(tag);
  for (const [key, value] of Object.entries(props || {})) {
    if (value === undefined || value === null || value === false) {
      continue;
    }
    if (key === "class") {
      element.className = value;
    } else if (key === "onclick") {
      element.addEventListener("click", value);
    } else if (key === "title" || key === "type" || key === "disabled") {
      element.setAttribute(key, value === true ? "" : String(value));
    } else {
      throw new Error(`h: ${key} is not an attribute a view sets`);
    }
  }
  for (const child of children.flat(Infinity)) {
    if (child === undefined || child === null || child === false) {
      continue;
    }
    element.append(child instanceof Node ? child : document.createTextNode(String(child)));
  }
  return element;
}

function show(...nodes) {
  document
    .getElementById("root")
    .replaceChildren(
      ...nodes
        .flat(Infinity)
        .filter((node) => node !== undefined && node !== null && node !== false && node !== ""),
    );
}

function when(iso) {
  if (!iso) {
    return "";
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return String(iso);
  }
  const { locale, timeZone } = zitadel.context();
  try {
    return date.toLocaleString(locale || undefined, {
      dateStyle: "medium",
      timeStyle: "short",
      timeZone: timeZone || undefined,
    });
  } catch {
    return date.toISOString();
  }
}

// text is any value as one line of text: objects as their JSON.
function text(value) {
  if (value === undefined || value === null) {
    return "";
  }
  return typeof value === "object" ? JSON.stringify(value) : String(value);
}

function section(title, ...body) {
  return h("section", null, h("h2", null, title), ...body);
}

function failed(error) {
  return h(
    "p",
    { class: "muted" },
    `Could not read this: ${error instanceof Error ? error.message : text(error)}`,
  );
}

function rows(pairs) {
  return h(
    "dl",
    null,
    pairs
      .filter(([, value]) => value !== undefined && value !== null && value !== "")
      .map(([label, value]) => [h("dt", null, label), h("dd", null, value)]),
  );
}

function badge(value, tone) {
  return h("span", { class: `badge ${tone || ""}` }, value);
}

function code(value) {
  return h("code", null, text(value));
}

// settle runs a read and keeps its failure, so one refused section does not
// take the others with it.
async function settle(promise) {
  try {
    return { value: await promise };
  } catch (error) {
    return { error };
  }
}
