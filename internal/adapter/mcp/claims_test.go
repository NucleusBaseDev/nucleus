package mcp_test

import (
	"context"
	"encoding/base64"
	nethttp "net/http"
	"slices"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	mcpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/mcp"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const (
	machineA = "Claude Code on MACHINE-A"
	machineB = "Claude Code on MACHINE-B"
)

// named is another agent with the same token and client name, whose requests
// carry the identifier in the header.
func (s *space) named(agent string) *space {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	s.t.Cleanup(cancel)
	header := nethttp.Header{"Authorization": {"Bearer " + s.token}, mcpadapter.AgentHeader: {agent}}
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "claude-code", Version: "1.0"}, nil).Connect(ctx, &sdk.StreamableClientTransport{
		Endpoint: s.ts.URL + "/mcp", HTTPClient: &nethttp.Client{Transport: withHeaders{header}}, MaxRetries: -1,
	}, &sdk.ClientSessionOptions{ProtocolVersion: v2026})
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = cs.Close() })
	other := *s
	other.cs = cs
	return &other
}

func (s *space) claimOf(key string) result {
	s.t.Helper()
	return s.ok("issue_get", args{"key": key}).obj("claim")
}

// Two agents with one token and one client name are told apart by the header
// alone.
func TestMCPClaims(t *testing.T) {
	s := newSpace(t)
	key := s.issue("Paint").str("key")
	s.issue("Sand")
	a, b := s.named(" "+machineA+" "), s.named(machineB)

	got := a.ok("issue_claim", args{"key": key, "place": "my-branch"}).obj("claim")
	if got.str("holder") != machineA || got.str("agent") != machineA || got.str("place") != "my-branch" || got.str("user") != "Vipin" ||
		got.str("client") != "claude-code" || got.str("kind") != "agent" || got["quiet"] != false || got.str("claimedAt") == "" {
		t.Fatalf("claim = %+v", got)
	}
	e := b.refused(pipeline.CodeConflict, "issue_claim", args{"key": key, "place": "my-branch"})
	held, _ := e.Details["claim"].(map[string]any)
	if e.Details["reason"] != "claimed" || held["holder"] != machineA || held["claimedAt"] != got.str("claimedAt") {
		t.Fatalf("refusal = %+v", e)
	}
	b.refused(pipeline.CodeConflict, "issue_claim", args{"key": key, "takeOver": true})
	b.refused(pipeline.CodeConflict, "issue_release", args{"key": key})

	for filter, want := range map[string][]string{"any": {key}, "none": {"BLD-2"}} {
		var keys []string
		for _, i := range s.ok("issue_list", args{"projectId": s.project, "claimed": filter}).list("issues") {
			keys = append(keys, i.str("key"))
			if held := i.obj("claim").str("holder"); (held == machineA) != (filter == "any") {
				t.Errorf("claimed %s: %s is held by %q", filter, i.str("key"), held)
			}
		}
		if !slices.Equal(keys, want) {
			t.Errorf("claimed %s = %v, want %v", filter, keys, want)
		}
	}

	a.ok("issue_release", args{"key": key})
	if got := s.claimOf(key); got != nil {
		t.Fatalf("claim after the release = %+v", got)
	}
	b.ok("issue_claim", args{"key": key})
	a.ok("issue_set_status", args{"key": key, "status": "Done"})
	if got := s.claimOf(key); got != nil {
		t.Fatalf("claim on a done issue = %+v", got)
	}
	var commands []string
	for _, x := range s.ok("issue_timeline", args{"key": key}).list("entries") {
		commands = append(commands, x.str("command"))
	}
	if want := []string{issues.CmdCreateIssue, issues.CmdClaimIssue, issues.CmdReleaseIssue, issues.CmdClaimIssue, issues.CmdSetStatus}; !slices.Equal(commands, want) {
		t.Errorf("timeline = %v, want %v", commands, want)
	}
}

// A client that can't set the header names itself in the call, and the
// argument wins over the header.
func TestMCPClaimAgentArgument(t *testing.T) {
	s := newSpace(t)
	key := s.issue("Paint").str("key")
	s.ok("issue_claim", args{"key": key, "agent": machineA})
	s.refused(pipeline.CodeConflict, "issue_claim", args{"key": key, "agent": machineB})
	s.refused(pipeline.CodeConflict, "issue_release", args{"key": key})
	b := s.named(machineB)
	b.refused(pipeline.CodeConflict, "issue_release", args{"key": key})
	b.ok("issue_release", args{"key": key, "agent": machineA})

	// Without any identifier, the user and the client's name are the holder.
	s.ok("issue_claim", args{"key": key})
	if got := s.claimOf(key); got.str("holder") != "Vipin (claude-code)" || got.str("agent") != "" {
		t.Fatalf("claim = %+v", got)
	}
}

// Every write carries the header: a comment and an uploaded file both count as
// the holder's activity, another agent's don't.
func TestMCPHolderActivity(t *testing.T) {
	s := newSpace(t)
	key := s.issue("Paint").str("key")
	a, b := s.named(machineA), s.named(machineB)
	last := a.ok("issue_claim", args{"key": key}).obj("claim").str("lastWriteAt")
	upload := args{"key": key, "name": "a.pdf", "contentBase64": base64.StdEncoding.EncodeToString([]byte("%PDF-1.7\n"))}
	for _, step := range []struct {
		name   string
		by     *space
		tool   string
		args   args
		counts bool
	}{
		{"another agent's comment", b, "issue_comment_add", args{"key": key, "markdown": "Mine?"}, false},
		{"another agent's file", b, "file_upload", upload, false},
		{"the holder's comment", a, "issue_comment_add", args{"key": key, "markdown": "Mine."}, true},
		{"the holder's file", a, "file_upload", upload, true},
		{"the holder's link", a, "issue_link", args{"key": key, "to": s.issue("Sand").str("key"), "type": "relates"}, true},
	} {
		revision := s.ok("issue_get", args{"key": key}).num("revision")
		step.by.ok(step.tool, step.args)
		read := s.ok("issue_get", args{"key": key})
		now := read.obj("claim").str("lastWriteAt")
		if (now != last) != step.counts {
			t.Errorf("%s: last write %s, was %s", step.name, now, last)
		}
		if step.tool == "file_upload" && read.num("revision") != revision {
			t.Errorf("%s moved the revision", step.name)
		}
		last = now
	}
}
