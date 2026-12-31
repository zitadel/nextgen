# ADR 106: Authorization for APIs and MCP Servers 2: Policy-based

> **Status:** Proposed
> **Date:** 2026-12-30
> **Context:** Token roles and scopes cannot answer questions about one particular thing.
> **Related:** ADR 105 (token-based authorization), ADR 032 (permission catalogs)
> **Amends:** ADR 034 (external permission management), on where customers’ own policies are written and checked

## Context

ADR 105 (token-based authorization) decides access with the roles and scopes in the login token. That answers “can this user delete lists?”. It cannot answer “can this user delete list 7?”, because only the application knows who owns list 7.

Today a developer writes such rules as code inside each tool. The rules are then spread across the application, they are hard to review, and every change needs a new release.

Zitadel needs rules that are written as policies, checked next to the application, and recorded for audit. A customer must be able to run checks without a call across the internet. In the future, the policies must come from a remote server, so that they can change without a release.

Zitadel already has a permission engine on the server (ADR 032, permission catalogs), which reads rules in the OpenFGA language and keeps the facts in the Zitadel database. It does not check rules inside a customer’s application, and it does not know the things of that application.

### Background

Any authorization system has to answer one question on every call: is this allowed? The policy enforcement point (PEP) sits in front of your code. It stops the call, asks, and obeys the answer. The policy decision point (PDP) gives the answer by reading the policies and the facts.

The PEP is always inside your application. The design choice is where the PDP lives.

In **remote evaluation**, the PDP is a server that the application reaches over the network.

```mermaid
flowchart LR
  app[Your app: PEP, enforces] -->|question, every call| pdp[Policy server: PDP, stores and decides]
  pdp -->|allow or deny, over the network| app
```

In **local evaluation**, the PDP runs next to the application, on the same machine or in the same cluster. It can run in two ways: inside the application’s own process, as WebAssembly, or as a sidecar, a second process beside the application.

```mermaid
flowchart LR
  subgraph yours[your machine or cluster]
    app[Your app: PEP, enforces] -->|question| pdp[OPA: PDP, decides]
    pdp -->|answer| app
  end
  pdp -.->|downloads| store[Policy store: holds policies]
```

| | Remote | Local |
|---|---|---|
| Each check crosses | the network | only your machine or cluster |
| A slow or failing server far away | slows or stops every application | does not stop checks, but a failing OPA beside the application does |
| Who runs the PDP | Zitadel | the customer |
| Decision records | arrive at one server | must be sent back by each PDP |

Two kinds of thing appear in discussions of this topic:

- An engine decides. [Open Policy Agent](https://www.openpolicyagent.org/docs/) (OPA), [OpenFGA](https://openfga.dev/docs) and [Cedar](https://docs.cedarpolicy.com/) are engines.
- A format describes the question. [AuthZEN](https://openid.net/specs/authorization-api-1_0.html) is an OpenID standard for the question and the answer between a PEP and a PDP, both local and remote. [COAZ](https://openid.github.io/authzen/authzen-coaz-mcp-binding-1_0.html) is a draft that says how an [MCP](https://modelcontextprotocol.io/) tool call becomes such a question.

## Decision

Zitadel will use [Open Policy Agent](https://www.openpolicyagent.org/docs/) (OPA) as the policy engine. Policies are written in Rego, the language of OPA.

**Who runs OPA.** The customer runs their own OPA server. Zitadel could later host OPA for customers, but that is optional: this decision does not need it, and Zitadel has not decided to build it. When they run their own, the normal setup is a sidecar: OPA in a second container beside their application. OPA publishes an [official container image](https://hub.docker.com/r/openpolicyagent/opa) and documents how to deploy it with [Docker](https://www.openpolicyagent.org/docs/deploy/docker) and on [Kubernetes](https://www.openpolicyagent.org/docs/deploy/k8s).

**How the SDK talks to it.** The SDK sends each question to that OPA server, whether it is the customer's or a hosted one, through its [REST API](https://www.openpolicyagent.org/docs/rest-api), JSON over HTTP. The application sends the facts with the question, such as the owner of a list.

**Switching between them.** The SDK code is the same for both, and only the address and the credentials change. An OPA server reached over a network needs authentication and encryption turned on.

**Policies from a web server.** OPA can [download its policies](https://www.openpolicyagent.org/docs/management-bundles) from a remote web server. It fetches one compressed file and checks for a newer one from time to time. The Zitadel policy store serves that file over HTTPS and [signs it](https://www.openpolicyagent.org/docs/management-bundles#signing), and OPA rejects a file whose signature does not match.

**Audit logging.** Zitadel provides an audit endpoint. OPA records each decision (who asked, what for, and the answer) and [sends these decision logs](https://www.openpolicyagent.org/docs/management-decision-logs) to that endpoint as compressed JSON. A customer who runs their own OPA turns this on in its configuration.

A decision log holds the facts sent with the question. OPA must [mask sensitive fields](https://www.openpolicyagent.org/docs/management-decision-logs#masking-sensitive-data) before it sends a log. The policy store ADR decides which fields are masked by default.

**Rules that always apply.**

- The SDK refuses a call unless OPA answers that it is allowed. An empty answer counts as a refusal.
- Scope and role rules from ADR 105 (token-based authorization) still apply.

### What this changes in ADR 034 (external permission management)

ADR 034 says that customers write their own permission models in the OpenFGA language and do not need to run a separate authorization service. This ADR changes that for policies: a customer writes policies in Rego and runs OPA. The rest of ADR 034 stays: app grants still put permission claims in the token, and the SDK checks them as ADR 105 (token-based authorization) describes.

### Where the SDK sits

```mermaid
flowchart LR
  c[Client app] -->|call| s[Zitadel SDK: checks token, PEP]
  s -->|if allowed| r[Your route]
  s <-->|asks over HTTP, gets allow or deny| o[OPA: PDP]
```

```mermaid
flowchart LR
  c[Claude Code agent] -->|tool call| s[Zitadel SDK: checks token, PEP]
  s -->|if allowed| t[Your tool]
  s <-->|asks over HTTP, gets allow or deny| o[OPA: PDP]
```

An illustration of a policy that lets only the owner delete a list:

```rego
package app.lists
import rego.v1

default allow := false

allow if {
  input.action == "delete_list"
  input.resource.owner == input.subject.id
}
```

### Why OPA

- It is a graduated project of the Cloud Native Computing Foundation.
- It ships as a server that runs next to the application, so no SDK has to contain an engine. Every SDK language, including PHP, only makes an HTTP call.
- It can [download policies](https://www.openpolicyagent.org/docs/management-bundles) from a web server, so a policy store can be added later without a change to the SDKs.
- It can [send its decisions](https://www.openpolicyagent.org/docs/management-decision-logs) to a server, which gives the audit trail a starting point.

### Delivery

| Step | What Zitadel builds | What the customer does |
|---|---|---|
| 1 | An OPA connector in each SDK and a guide to run OPA safely | Runs OPA and keeps the policies, for example in Git |
| 2 | A policy store that OPA downloads from | Manages the policies in Zitadel |
| 2 | An audit endpoint that receives decision logs, keeps them and shows them | Turns on decision logs in OPA |

## Consequences

### Positive

The SDKs stay small, because OPA runs outside them. Bundling a policy engine such as Cedar would add a WebAssembly runtime to most SDKs. Rules can later change without a release of the application, and each decision that OPA makes can be recorded for audit.

### Negative

Customers who use policies must run OPA. Where they cannot run it beside the application, as on many edge platforms, they reach it over the network or use scopes and roles only. Zitadel must build a policy store before rules and audit records can be managed in Zitadel.

The product also gets a second rule language, because the server uses OpenFGA (ADR 032, permission catalogs). Zitadel accepts this because OpenFGA can be built into Go programs only. As a sidecar it would need its own database, with a copy of each application’s facts kept current.

### Neutral

Only checks that OPA decides are in the audit trail. Scope and role checks are not. A separate policy store ADR (to do) will describe where OPA downloads policies and where it sends its decisions.

## Alternatives considered

Zitadel looked at two other engines. Cedar gives Zitadel no server to run or host, and OpenFGA needs a copy of each application's data.

### Cedar

[Cedar](https://docs.cedarpolicy.com/) is an open source policy language and a library that decides. It is not a server.

- The Cedar project publishes no official server and no sidecar container. The sidecar we found, [cedar-agent](https://github.com/permitio/cedar-agent), comes from another company.
- There is therefore no official remote protocol. For remote checks, Zitadel would have to build and run a policy service itself.
- Cedar downloads no policies and records no decisions. Zitadel would have to build both.
- It can run inside the application, but then every SDK language has to carry the engine and keep it up to date.
- That adds about 30 MB for .NET and Python. In a Zitadel test it did not work for PHP, or for .NET on Alpine Linux.

### OpenFGA

[OpenFGA](https://openfga.dev/docs) is a server that answers questions from relationships it stores, such as “Anna owns list 7”.

- It decides from facts in its own database. An application can send a few facts with a question, but for real use it has to copy its facts into that database and keep them current.
- It can be built into Go programs only. Every other SDK would need it as a second service with a database.
- It is a good fit for rules that follow long chains of relationships, which most Zitadel customers do not need to start with.

ADR 032 (permission catalogs) stays in place for the permissions of Zitadel itself.
