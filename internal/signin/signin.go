// Package signin gets the person's own short-lived token from their
// operating system's sign-in broker, for a service the estate names, so a
// program on the machine can call that service as the person with no key
// or password kept on the machine.
package signin

import (
	"context"
	"errors"
	"time"
)

// Request is what the broker is asked for.
type Request struct {
	Authority string   // the identity provider's authority, such as https://login.example.com/<tenant>
	Client    string   // the public client the estate registered for its machines
	Redirect  string   // the client's redirect URI the broker answers on; empty takes the broker's default
	Scopes    []string // the service's scopes
}

// Token is a short-lived access token and when it ends.
type Token struct {
	Value   string
	Expires time.Time
}

// Broker hands out the person's tokens without showing anything.
type Broker interface {
	Token(ctx context.Context, r Request) (Token, error)
}

// ErrNoBroker says this machine or this build has no broker Tender can use.
var ErrNoBroker = errors.New("no sign-in broker")
