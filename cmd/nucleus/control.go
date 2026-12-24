// The local control channel (unlock-signin): one request over a connection
// that only the server's own account can make. control_unix.go and
// control_windows.go open that connection and check who is at each end; all
// else is here.

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"uuid"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const controlMax = 4096
const controlTimeout = 5 * time.Second
const controlDir = ".control"
const controlMaxClients = 8

type controlRequest struct {
	Username  string `json:"username"`
	RequestID string `json:"requestId"`
	Deadline  int64  `json:"deadline"`
}
type controlResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type localControl struct {
	ln      net.Listener
	done    chan struct{}
	closing atomic.Bool
}

func startControl(data string, d *pipeline.Dispatcher, limit *httpadapter.SignInLimiter, log *slog.Logger) (*localControl, error) {
	return startControlWithHook(data, d, limit, log, nil)
}

func startControlWithHook(data string, d *pipeline.Dispatcher, limit *httpadapter.SignInLimiter, log *slog.Logger, admitted func()) (*localControl, error) {
	ln, err := listenControl(data)
	if err != nil {
		return nil, err
	}
	c := &localControl{ln: ln, done: make(chan struct{})}
	go func() {
		var workers sync.WaitGroup
		slots := make(chan struct{}, controlMaxClients)
		defer func() { workers.Wait(); close(c.done) }()
		for {
			conn, err := ln.Accept()
			if err != nil {
				if !c.closing.Load() {
					log.Warn("local sign-in recovery unavailable", slog.String("error", err.Error()))
				}
				return
			}
			deadline := time.Now().Add(controlTimeout)
			select {
			case slots <- struct{}{}:
				workers.Add(1)
				go func() {
					defer workers.Done()
					defer func() { <-slots }()
					if !controlPeerAllowed(conn) {
						_ = conn.Close()
						return
					}
					if admitted != nil {
						admitted()
					}
					handleControl(conn, d, limit, deadline)
				}()
			default:
				_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
				_ = json.NewEncoder(conn).Encode(controlResponse{Error: "recovery busy; retry"})
				_ = conn.Close()
			}
		}
	}()
	return c, nil
}

func (c *localControl) Close() { c.closing.Store(true); _ = c.ln.Close(); <-c.done }

func handleControl(conn net.Conn, d *pipeline.Dispatcher, limit *httpadapter.SignInLimiter, deadline time.Time) {
	defer conn.Close()
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	_ = conn.SetDeadline(deadline)
	line, err := bufio.NewReader(io.LimitReader(conn, controlMax+1)).ReadBytes('\n')
	var req controlRequest
	if err != nil || len(line) > controlMax || json.Unmarshal(line, &req) != nil || strings.TrimSpace(req.Username) == "" {
		_ = json.NewEncoder(conn).Encode(controlResponse{Error: "invalid or oversized request"})
		return
	}
	id, err := uuid.Parse(req.RequestID)
	if err != nil || id[6]>>4 != 7 || id[8]&0xc0 != 0x80 || id.String() != req.RequestID {
		_ = json.NewEncoder(conn).Encode(controlResponse{Error: "invalid request ID"})
		return
	}
	if req.Deadline <= 0 {
		return
	}
	requestedDeadline := time.Unix(0, req.Deadline)
	if requestedDeadline.Before(deadline) {
		var stop context.CancelFunc
		ctx, stop = context.WithDeadline(ctx, requestedDeadline)
		defer stop()
	}
	if ctx.Err() != nil || !time.Now().Before(deadline) || !time.Now().Before(requestedDeadline) {
		return
	}
	payload, err := json.Marshal(struct {
		Username string `json:"username"`
	}{Username: req.Username})
	if err == nil {
		_, err = d.Dispatch(ctx, pipeline.Envelope{CommandID: req.RequestID, Name: org.CmdRecordLocalUnlock, Payload: payload})
	}
	if err != nil {
		_ = json.NewEncoder(conn).Encode(controlResponse{Error: "account lookup or audit failed"})
		return
	}
	if !limit.UnlockUsernameBefore(ctx, req.Username) {
		return
	}
	_ = json.NewEncoder(conn).Encode(controlResponse{OK: true})
}

func unlockSignIn(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("unlock-signin", flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", envOr("NUCLEUS_DATA_DIR", "data"), "data directory (env NUCLEUS_DATA_DIR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 || strings.TrimSpace(fs.Arg(0)) == "" {
		return errors.New("unlock-signin: provide one username")
	}
	requestID := uuid.NewV7().String()
	deadline := time.Now().Add(controlTimeout)
	req, err := json.Marshal(controlRequest{Username: fs.Arg(0), RequestID: requestID, Deadline: deadline.UnixNano()})
	if err != nil {
		return err
	}
	if len(req)+1 > controlMax {
		return errors.New("unlock-signin: username is too long")
	}
	conn, err := dialControl(*data, deadline)
	if err != nil {
		return fmt.Errorf("unlock-signin: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return fmt.Errorf("unlock-signin: request outcome unknown (request ID %s); check audit log before retrying: %w", requestID, err)
	}
	line, err := bufio.NewReader(io.LimitReader(conn, controlMax+1)).ReadBytes('\n')
	var res controlResponse
	if err != nil || len(line) > controlMax || json.Unmarshal(line, &res) != nil {
		return fmt.Errorf("unlock-signin: no valid response from server; request outcome unknown (request ID %s); check audit log before retrying", requestID)
	}
	if (res.OK && res.Error != "") || (!res.OK && res.Error == "") {
		return fmt.Errorf("unlock-signin: invalid response from server; request outcome unknown (request ID %s); check audit log before retrying", requestID)
	}
	if res.Error != "" {
		return fmt.Errorf("unlock-signin: %s", res.Error)
	}
	fmt.Fprintf(stdout, "Sign-in username lock cleared. Request ID: %s\n", requestID)
	return nil
}
