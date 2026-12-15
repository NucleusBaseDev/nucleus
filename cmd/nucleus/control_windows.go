//go:build windows

package main

import (
	"errors"
	"io"
	"log/slog"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// errControlUnsupported: the local control socket's safety rests on Unix
// file ownership and peer credentials, which Windows doesn't give. The
// server runs on Windows for development and testing only (BEN-77), so
// serve starts without local sign-in recovery and unlock-signin refuses.
var errControlUnsupported = errors.New("local admin control (unlock-signin) is not supported on Windows")

type localControl struct{}

func startControl(string, *pipeline.Dispatcher, *httpadapter.SignInLimiter, *slog.Logger) (*localControl, error) {
	return nil, errControlUnsupported
}

func (*localControl) Close() {}

func unlockSignIn([]string, io.Writer, io.Writer) error {
	return errors.New("unlock-signin: " + errControlUnsupported.Error())
}
