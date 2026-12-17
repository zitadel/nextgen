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

# How far a user has got in one login: 0 nothing proven, 1 a credential
# proven, 2 a credential proven and the MFA check met.
#
# Signing in with a password or a provider proves a credential. A passkey
# sign-in also meets MFA (ADR 097, release_validator.go). Registering a
# passkey meets MFA too, but the engine refuses it until the user has proven
# a credential in this login: an existing user holds no sign-up proof.
proves_mfa(move) if move.kind in {"passkey", "passkey_register"}

allowed_at(move, level) if {
	move.kind == "passkey_register"
	level >= 1
}

allowed_at(move, _) if move.kind != "passkey_register"

level_after(level, move) := 2 if {
	proves_mfa(move)
} else := max([level, 1]) if {
	move.needs != "nothing"
} else := level

# A position is a step plus the level reached so far.
pos(step, level) := sprintf("%s|%d", [step, level])

levels := [0, 1, 2]

# Every move a user of this kind can make in one flow.
moves(flow, kind) := {pos(name, level): nexts |
	some name, step in flow.steps
	some level in levels
	nexts := {pos(move.to, level_after(level, move)) |
		some move in object.get(step, "moves", [])
		can_press(move, kind)
		allowed_at(move, level)
	}
}

reached(flow, kind) := graph.reachable(moves(flow, kind), {pos(flow.entry, 0)})

# The engine hands off only a user who proved a credential, and with
# mfa_enabled only one who also met the MFA check (routing.go).
done_ok(level) if {
	not input.mfa_enabled
	level >= 1
}

done_ok(2)

logs_in(flow, kind) if {
	some name, step in flow.steps
	step.complete
	some level in levels
	pos(name, level) in reached(flow, kind)
	done_ok(level)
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
