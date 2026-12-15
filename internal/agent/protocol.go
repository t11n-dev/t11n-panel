// Package agent is the privileged side of the panel. The web panel runs as an
// unprivileged user and talks to the root agent over a Unix socket. The agent
// only executes a fixed set of named operations with validated parameters:
// it never runs a shell command string sent by the caller.
//
// Wire format: one request per connection. The client writes one JSON
// Request line; the agent answers with NDJSON Events: zero or more "log"
// events, then exactly one "result" or "error".
package agent

import "encoding/json"

type Request struct {
	Op     string          `json:"op"`
	Params json.RawMessage `json:"params,omitempty"`
}

type Event struct {
	Type  string          `json:"type"` // log | result | error
	Line  string          `json:"line,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
	Error string          `json:"error,omitempty"`
}

const maxRequestBytes = 8 << 20 // file editor saves up to 5 MiB
