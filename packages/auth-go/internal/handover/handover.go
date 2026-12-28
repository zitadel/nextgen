// Package handover lets the root package give a key set the keys of another one,
// which package jose keeps from users.
package handover

// MoveKeys is set by package jose. It takes two *jose.ZitadelKeySet and gives the
// one of a new address the keys of the old one, as stale keys.
var MoveKeys func(from, to any)
