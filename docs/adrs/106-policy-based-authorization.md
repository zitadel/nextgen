# ADR 106: Authorization for APIs and MCP Servers 2: Policy-based

> **Status:** Proposed
>
> **Needs:**
>
> - Zitadel issues tokens for a customer’s own API
> - A policy store with its own ADR (step 2)
> - An audit endpoint (step 2)
>
> **Date:** 2026-12-30
> **Context:** Token roles and scopes cannot answer questions about one particular thing.

## Context

This is the second of two ADRs on authorization (deciding what a caller may do). The first is [ADR 105 (token-based authorization)](105-token-based-authorization.md).

In ADR 105, the SDK decides access from the roles and scopes in the login token. That answers “can this user delete lists?”. It cannot answer “can this user delete list 7?”, because only the application knows who owns list 7.

ADR 105 leaves such rules in application code. Today a developer writes them inside each tool. The rules are then spread across the application, they are hard to review, and every change needs a new release.

Zitadel wants rules that are written as policies, checked next to the application, and recorded for audit. A check must work without a call across the internet.

The Zitadel server already has a permission engine ([ADR 032](032-permission-catalogs.md), permission catalogs). It reads rules in the language of [OpenFGA](https://openfga.dev/docs), an open source permission system. It keeps its facts, such as who owns what, in the Zitadel database. It does not check rules inside a customer’s application, and it does not know that application’s data.

### Terminology

| Term | Meaning |
|---|---|
| Policy | A rule, kept outside the application code, that says what is allowed. |
| PEP (policy enforcement point) | The part that stops a call, asks, and obeys the answer. Here it is the Zitadel SDK. |
| PDP (policy decision point) | The part that reads the policies and the facts and answers. |
| OPA ([Open Policy Agent](https://www.openpolicyagent.org/docs/)) | The policy engine that this ADR chooses. |
| Rego | The language of OPA policies. |
| Sidecar | A second container that runs beside the application. |

### Background

The PEP is always inside the customer’s application. The choice is where the PDP runs.

In **remote evaluation**, the PDP is a server that the application reaches over the network.

```mermaid
flowchart LR
  app[Customer's app: PEP] -->|question, every call| pdp[Policy server: PDP]
  pdp -->|allow or deny, over the network| app
```

In **local evaluation**, the PDP runs on the same machine or in the same cluster as the application. It can run inside the application’s own process or as a sidecar.

```mermaid
flowchart LR
  subgraph yours[Customer's machine or cluster]
    app[Customer's app: PEP] -->|question| pdp[Policy engine: PDP]
    pdp -->|answer| app
  end
  pdp -.->|downloads| store[Policy store: holds policies]
```

| | Remote | Local |
|---|---|---|
| Each check travels over | the network | only the customer’s machine or cluster |
| If the policy server is slow or fails | every application slows or stops | only the application beside it slows or stops |
| Who runs the PDP | the customer, or a hosting provider | the customer |
| Records of decisions | are already on one server | each PDP must send them to a central server |

## Decision

### 1. What the SDKs do

Approving this ADR approves step 1: OPA as the policy engine, and a connector to it in each SDK. Step 2 needs its own ADR.

Zitadel will use Open Policy Agent (OPA) as the policy engine. For each call, the SDK asks an OPA server whether the call is allowed.

The SDK uses the OPA [REST API](https://www.openpolicyagent.org/docs/rest-api), which is JSON over HTTP. It does not use [AuthZEN](https://openid.net/specs/authorization-api-1_0.html), the OpenID standard for such questions. The standard OPA server has no AuthZEN endpoint. It needs an [extra proxy](https://github.com/open-policy-agent/contrib/tree/main/authzen/authzen-proxy), which the customer would also have to run.

Zitadel chose OPA for these reasons:

- It is a graduated project of the Cloud Native Computing Foundation.
- It is a server that can run next to the application, so no SDK has to contain an engine.
- It can already [download policies](https://www.openpolicyagent.org/docs/management-bundles) and [send its decisions](https://www.openpolicyagent.org/docs/management-decision-logs), so Zitadel can add both later without changing the SDKs.

### 2. Which SDKs

The same supported SDKs as in [ADR 104 (securing MCP servers)](104-sdks-for-securing-mcp-servers.md).

### 3. What a customer writes

A customer writes policies in Rego. This example lets only the owner delete a list. `input` is what the SDK sends to OPA. The SDK fills in the user and the action. The application must supply the facts, such as who owns the list.

```rego
package app.lists
import rego.v1

default allow := false

allow if {
  input.action == "delete_list"
  input.resource.owner == input.subject.id
}
```

The application passes those facts to the SDK. In pseudocode:

```text
function delete_list(request):
    list = load_list(request.id)
    require_allowed(request, "delete_list", resource = { type: "list", id: list.id, owner: list.owner })
    delete(list)
```

### 4. How it works

The check runs inside the route or tool, after the application loads the facts and before it changes or returns data.

The SDK calls the OPA REST API. It sends the question under `input` and reads the answer under `result`. Zitadel chooses the fields `subject`, `action` and `resource`:

```json
{
  "input": {
    "subject": { "id": "user-1", "scopes": ["lists:write"] },
    "action": "delete_list",
    "resource": { "type": "list", "id": "7", "owner": "user-1" }
  }
}
```

Only the answer `{"result": true}` allows the call.

The customer runs the OPA server. The normal setup is a sidecar. OPA publishes an [official container image](https://hub.docker.com/r/openpolicyagent/opa) and documents how to deploy it with [Docker](https://www.openpolicyagent.org/docs/deploy/docker) and on [Kubernetes](https://www.openpolicyagent.org/docs/deploy/k8s). Zitadel does not host OPA.

```mermaid
flowchart LR
  c[Client app]
  subgraph api[Customer's API]
    s[Zitadel SDK: checks token, PEP]
    r[Route]
  end
  c -->|call| s
  s -->|if allowed| r
  s <-->|question, answer| o[OPA: PDP]
```

```mermaid
flowchart LR
  c[AI agent]
  subgraph mcp[Customer's MCP server]
    s[Zitadel SDK: checks token, PEP]
    t[Tool]
  end
  c -->|tool call| s
  s -->|if allowed| t
  s <-->|question, answer| o[OPA: PDP]
```

Zitadel delivers this in two steps:

| Step | What Zitadel builds | What the customer does |
|---|---|---|
| 1 | An OPA connector in each SDK and a guide to run OPA safely | Runs OPA and keeps the policies, for example in Git |
| 2 | A policy store that OPA downloads from | Manages the policies in Zitadel |
| 2 | An audit endpoint that receives decision logs, keeps them and shows them | Turns on decision logs in OPA |

**Policy store (step 2).** A policy store is a server that holds the customer’s policies. OPA fetches them as one compressed file and checks for a newer one from time to time. The store serves the file over HTTPS and [signs it](https://www.openpolicyagent.org/docs/management-bundles#signing). OPA rejects a file whose signature does not match.

**Audit endpoint (step 2).** OPA records each decision: who asked, what for, and the answer. It sends these records, called decision logs, to a Zitadel web address. The customer turns this on in the OPA configuration. A decision log includes the facts that the application sent, which can be sensitive. OPA must [hide sensitive fields](https://www.openpolicyagent.org/docs/management-decision-logs#masking-sensitive-data) before it sends a log. The policy store ADR will decide which fields OPA hides by default.

**What this changes in earlier ADRs.** [ADR 034 (external permission management)](034-external-permission-management.md) says that customers write permission rules in the OpenFGA language and need no separate authorization service. ADR 032 (permission catalogs) planned one engine for Zitadel’s and customers’ rules. This ADR changes both for policies: the customer writes them in Rego and runs OPA. Customers still give users access to apps, and tokens still carry the result. The Zitadel server still uses its engine for Zitadel’s own permissions. ADR 032 rejected a sidecar because it needs its own copy of the facts, which can be out of date. OPA needs no copy here, because the application sends current facts with each question. OPA does not filter lists, so the application still does that in its own query. ADR 066 (operation policies) uses another language, CEL, inside the Zitadel server, and leaves Rego open for an engine outside it.

### 5. Rules that always apply

- The SDK refuses a call unless OPA clearly allows it. If OPA is down, too slow or gives an empty answer, the SDK refuses the call.
- Scope and role rules from ADR 105 (token-based authorization) still apply. A policy does not replace them.
- Only the application may reach OPA. OPA accepts calls without a login by default, and anyone who can change its policies controls access.
- If the SDK reaches OPA over a network, the customer must turn on authentication and encryption.

### 6. Not in the first version

- The policy store and the audit endpoint (step 2).

## Consequences

### Positive

The SDKs stay small, because OPA runs outside them. Rules can change without a release of the application, because OPA loads them separately. After step 2, Zitadel can keep a record of each OPA decision.

### Negative

Customers who use policies must run OPA. Zitadel also moves away from OpenFGA for customers’ policies: the server keeps OpenFGA, and customers write Rego.

## Alternatives considered

Zitadel looked at two other engines. The [Cedar](https://docs.cedarpolicy.com/) project offers no server. OpenFGA needs a copy of each application’s data.

### Cedar

Cedar is an open source policy language and a library that decides.

- The Cedar project publishes no official server and no sidecar container. The one sidecar that Zitadel found, [cedar-agent](https://github.com/permitio/cedar-agent), comes from another company.
- There is therefore no official remote protocol. For remote checks, Zitadel would have to build and run a policy service itself.
- Cedar downloads no policies and records no decisions. Zitadel would have to build both.
- It can run inside the application, but then every SDK has to carry the engine and a WebAssembly runtime, and keep them up to date.
- The Cedar engine makes some SDKs about 30 MB larger. In a Zitadel test, it did not work in every language.

### OpenFGA

OpenFGA is a server that answers questions from relationships it stores, such as “Anna owns list 7”.

- It is possible to use it, but customers would have to copy their facts into its database, as records called tuples, and keep them current. That would tie customers to OpenFGA, and choosing it later means a rethink.
- It can be built into Go programs only. Applications in other languages would need it as a second service with a database.
- It is a good fit for rules that follow long chains of relationships, which most Zitadel customers do not need to start with.

## References

- [Open Policy Agent AuthZEN proxy](https://github.com/open-policy-agent/contrib/tree/main/authzen/authzen-proxy)
- [ADR 032 (permission catalogs)](032-permission-catalogs.md)
- [ADR 034 (external permission management)](034-external-permission-management.md)
- [ADR 066 (operation policies)](066-operation-policies.md)
- [ADR 082 (the OAuth and OpenID Connect server)](082-oauth-and-oidc-server.md)
- [ADR 104 (securing MCP servers)](104-sdks-for-securing-mcp-servers.md)
- [ADR 105 (token-based authorization)](105-token-based-authorization.md)
- [Open Policy Agent](https://www.openpolicyagent.org/docs/)
- [Open Policy Agent REST API](https://www.openpolicyagent.org/docs/rest-api)
- [AuthZEN Authorization API 1.0](https://openid.net/specs/authorization-api-1_0.html)
- [Open Policy Agent issue 8449: AuthZEN support](https://github.com/open-policy-agent/opa/issues/8449)
- [Open Policy Agent bundles](https://www.openpolicyagent.org/docs/management-bundles)
- [Open Policy Agent decision logs](https://www.openpolicyagent.org/docs/management-decision-logs)
- [Open Policy Agent container image](https://hub.docker.com/r/openpolicyagent/opa)
- [Open Policy Agent on Docker](https://www.openpolicyagent.org/docs/deploy/docker)
- [Open Policy Agent on Kubernetes](https://www.openpolicyagent.org/docs/deploy/k8s)
- [Open Policy Agent bundle signing](https://www.openpolicyagent.org/docs/management-bundles#signing)
- [Open Policy Agent decision log masking](https://www.openpolicyagent.org/docs/management-decision-logs#masking-sensitive-data)
- [Cedar](https://docs.cedarpolicy.com/)
- [cedar-agent](https://github.com/permitio/cedar-agent)
- [OpenFGA](https://openfga.dev/docs)
