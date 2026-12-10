package server

import (
	"context"
	"errors"
	"slices"
)

type ShutdownFunc func(context.Context) error

type ShutdownFuncs struct {
	funcs []ShutdownFunc
}

func (sfs *ShutdownFuncs) Exec(ctx context.Context) error {
	var err error
	for _, v := range slices.Backward(sfs.funcs) {
		err = errors.Join(err, v(ctx))
	}
	return err
}

func (sfs *ShutdownFuncs) Add(sf ShutdownFunc) {
	sfs.funcs = append(sfs.funcs, sf)
}
