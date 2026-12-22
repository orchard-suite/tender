//go:build !((darwin && cgo) || windows)

package msalruntime

import (
	"context"
	"fmt"
	"runtime"

	"github.com/orchard-suite/tender/internal/signin"
)

// Broker is never opened here.
type Broker struct{}

// Open says this system has no broker Tender can reach.
func Open(string) (*Broker, error) {
	return nil, fmt.Errorf("%w: Tender reaches the sign-in broker only on macOS and Windows, not %s", signin.ErrNoBroker, runtime.GOOS)
}

// Token is never reached.
func (*Broker) Token(context.Context, signin.Request) (signin.Token, error) {
	return signin.Token{}, signin.ErrNoBroker
}
