package zitadel.lockout

import rego.v1

# ── How the engine behaves ─────────────────────────────────────────
#
# This half mirrors the flow engine and changes when the engine does.

# A user can press a move when the schema enables what it needs, the user
# holds it, and the user carries every field the move looks them up by.
can_press(move, kind) if {
	needs_ok(move, kind)
	every field in object.get(move, "needs_fields", []) {
		not field in object.get(kind, "missing", [])
	}
}

needs_ok(move, _) if move.needs == "nothing"

needs_ok(move, kind) if {
	move.needs != "nothing"
	move.needs in kind.has
	move.needs in input.schemas[kind.schema].methods
}

# A passkey sign-in or registration is the only check that meets
# mfa_enabled so far (ADR 097, release_validator.go).
proves_mfa(move) if move.kind in {"passkey", "passkey_register"}

mfa_after(done, move) := true if {
	done
} else := true if {
	proves_mfa(move)
} else := false

# A position is a step plus whether the MFA check is done so far.
pos(step, done) := sprintf("%s|%v", [step, done])

# Every move a user of this kind can make in one flow.
moves(flow, kind) := {pos(name, done): nexts |
	some name, step in flow.steps
	some done in [true, false]
	nexts := {pos(move.to, mfa_after(done, move)) |
		some move in object.get(step, "moves", [])
		can_press(move, kind)
	}
}

reached(flow, kind) := graph.reachable(moves(flow, kind), {pos(flow.entry, false)})

# The engine refuses the handoff without the MFA check (routing.go).
done_ok(_) if not input.mfa_enabled

done_ok(done) if done == true

logs_in(flow, kind) if {
	some name, step in flow.steps
	step.complete
	some done in [true, false]
	pos(name, done) in reached(flow, kind)
	done_ok(done)
}

# A user signs in through any flow on their schema.
signs_in(kind) if {
	some flow in input.flows
	flow.schema == kind.schema
	logs_in(flow, kind)
}

# ── The checks ─────────────────────────────────────────────────────

deny contains finding if {
	some kind in input.user_kinds
	not signs_in(kind)
	finding := {
		"schema": kind.schema,
		"has": kind.has,
		"missing": object.get(kind, "missing", []),
		"users": kind.count,
		"stuck_at": stuck_at(kind),
	}
}

# Where the user ends up: the steps they reach, for the message.
stuck_at(kind) := sort({step |
	some flow in input.flows
	flow.schema == kind.schema
	some p in reached(flow, kind)
	step := split(p, "|")[0]
})

# New users signing up with a provider need every required field either
# sent by the provider or asked for on some step.
deny contains finding if {
	some slug, claims in input.idp_claims
	some schema, info in input.schemas
	"sso" in info.methods
	some field in object.get(info, "required", [])
	not field in claims
	not field in object.get(info, "asked", [])
	finding := {"schema": schema, "provider": slug, "never_sent": field}
}
