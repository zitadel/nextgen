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
	method_of(move.needs) in input.schemas[kind.schema].methods
}

# Signing in with a connection is enabled by the schema's sso method; the
# user holds a link to that one connection, so the move needs "sso:<slug>".
method_of(needs) := "sso" if startswith(needs, "sso:")

method_of(needs) := needs if not startswith(needs, "sso:")

# What a login has proven so far, as a set of facts:
#
#   c  a credential: a password, a passkey or a provider sign-in
#   k  a knowledge factor: a password, or a passkey that verified the user
#   p  a possession factor: a passkey
#
# mfa_enabled needs the policy's factor_types >= 2 (knowledge and
# possession), which is c, k and p together (authentication.json,
# FactorTypes in auth_check.go). A provider sign-in proves c and no factor
# type. Registering a passkey adds p (and k when it verified the user), but
# the engine refuses it until the user has proven a credential in this
# login: an existing user holds no sign-up proof.
gives(move, _, _, "c") if move.needs != "nothing"

gives(move, _, _, "k") if move.needs == "password"

gives(move, _, _, "p") if is_passkey(move)

gives(move, kind, optimistic, "k") if {
	is_passkey(move)
	verifies_user(kind, optimistic)
}

is_passkey(move) if move.kind in {"passkey", "passkey_register"}

# The passkey challenge asks for user verification "required" when the schema
# has no password to add a factor, and "preferred" otherwise
# (PasskeyUserVerificationUnderMFA). Whether a stored passkey verifies its
# user is not recorded, so under "preferred" it is unknown: the conservative
# pass counts possession only, the optimistic pass counts both.
verifies_user(kind, _) if not "password" in input.schemas[kind.schema].methods

verifies_user(_, true)

allowed_at(move, state) if {
	move.kind == "passkey_register"
	"c" in state_set(state)
}

allowed_at(move, _) if move.kind != "passkey_register"

facts := ["c", "k", "p"]

# A state is the facts proven so far, written as a string such as "ckp".
states := ["", "c", "k", "p", "ck", "cp", "kp", "ckp"]

state_set(state) := {fact | some fact in facts; contains(state, fact)}

state_after(state, move, kind, optimistic) := concat("", [fact |
	some fact in facts
	fact in (state_set(state) | {f | some f in facts; gives(move, kind, optimistic, f)})
])

# A position is a step plus the state reached so far.
pos(step, state) := sprintf("%s|%s", [step, state])

# Every move a user of this kind can make in one flow.
moves(flow, kind, optimistic) := {pos(name, state): nexts |
	some name, step in flow.steps
	some state in states
	nexts := {pos(move.to, state_after(state, move, kind, optimistic)) |
		some move in object.get(step, "moves", [])
		can_press(move, kind)
		allowed_at(move, state)
	}
}

reached(flow, kind, optimistic) := graph.reachable(moves(flow, kind, optimistic), {pos(flow.entry, "")})

# The engine hands off only a user who proved a credential, and with
# mfa_enabled only one who also proved two factor types (routing.go).
done_ok(state) if {
	not input.mfa_enabled
	"c" in state_set(state)
}

done_ok(state) if {
	input.mfa_enabled
	state_set(state) == {"c", "k", "p"}
}

logs_in(flow, kind, optimistic) if {
	some name, step in flow.steps
	step.complete
	some state in states
	pos(name, state) in reached(flow, kind, optimistic)
	done_ok(state)
}

# A user signs in through any flow on their schema.
signs_in(kind, optimistic) if {
	some flow in input.flows
	flow.schema == kind.schema
	logs_in(flow, kind, optimistic)
}

# ── The checks ─────────────────────────────────────────────────────

deny contains finding if {
	some kind in input.user_kinds
	not signs_in(kind, false)
	finding := {
		"schema": kind.schema,
		"has": kind.has,
		"missing": object.get(kind, "missing", []),
		"users": kind.count,
		"stuck_at": stuck_at(kind),
		"conditional": conditional(kind),
	}
}

# Set when the users sign in only if their passkey verifies them.
conditional(kind) := "passkey_user_verification" if {
	signs_in(kind, true)
} else := ""

# Where the user ends up: the steps they reach, for the message.
stuck_at(kind) := sort({step |
	some flow in input.flows
	flow.schema == kind.schema
	some p in reached(flow, kind, false)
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
