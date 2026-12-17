// Package domain stands in for internal/domain in the errors.As fixture: it
// declares the ErrXxx constructors and the Error type the analysis keys on.
//
// It lives under testdata so the go tool leaves it out of ./... — it exists
// only to be loaded by name from erroranalysis_test.go.
package domain

import "fmt"

type Error struct {
	code string
}

func (e *Error) Error() string { return e.code }

func ErrFixtureInner() error { return &Error{code: "fixture.inner"} }

func ErrFixtureOuter() error { return newError("fixture.outer", nil) }

func ErrFixtureA() error { return newError("fixture.a", nil) }

func ErrFixtureB() error { return newError("fixture.b", nil) }

// ErrFixtureWrapping is ErrFixtureA with a cause.
func ErrFixtureWrapping(parent error) error { return newError("fixture.a", parent) }

// ErrFixtureCaused is ErrFixtureA with a cause the constructor makes itself.
func ErrFixtureCaused() error { return newError("fixture.a", fmt.Errorf("caused")) }

func newError(code string, _ error) error { return &Error{code: code} }
