//go:build (darwin && cgo) || windows

package msalruntime

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/orchard-suite/tender/internal/signin"
)

// handle is any of MSALRuntime's handles. An error handle of 0 is success.
type handle = uintptr

// api is the part of MSALRuntime Tender calls, one method per function,
// bound per operating system.
type api interface {
	startup() handle
	createAuthParameters(client, authority string, out *handle) handle
	setRequestedScopes(p handle, scopes string) handle
	setRedirectURI(p handle, uri string) handle
	signInSilently(p handle, correlation string, id uintptr, async *handle) handle
	accessToken(r handle, size *int32) (string, handle)
	expiresOn(r handle, t *int64) handle
	resultError(r handle, out *handle) handle
	status(e handle, s *int32) handle
	errorCode(e handle, c *int64) handle
	errorContext(e handle, size *int32) (string, handle)
	releaseError(e handle)
	releaseAuthResult(r handle)
	releaseAuthParameters(p handle)
	releaseAsyncHandle(a handle)
}

// Broker asks MSALRuntime for the person's token.
type Broker struct{ api api }

var (
	openOnce sync.Once
	opened   *Broker
	openErr  error
)

// Open loads the library this build carries, writing it under dir first,
// and starts it once for the process.
func Open(dir string) (*Broker, error) {
	openOnce.Do(func() {
		path, err := Library(dir)
		if err != nil {
			openErr = err
			return
		}
		a, err := load(path)
		if err != nil {
			openErr = fmt.Errorf("%w: load %s: %v", signin.ErrNoBroker, path, err)
			return
		}
		b := &Broker{api: a}
		if e := a.startup(); e != 0 {
			openErr = b.fail("start", e)
			return
		}
		opened = b
	})
	return opened, openErr
}

// Token signs the device's person in silently and returns their token for
// the request's scopes. It never shows anything: a person the broker has
// no sign-in for gets an error that says so.
func (b *Broker) Token(ctx context.Context, r signin.Request) (signin.Token, error) {
	var p handle
	if e := b.api.createAuthParameters(r.Client, r.Authority, &p); e != 0 {
		return signin.Token{}, b.fail("take the request", e)
	}
	defer b.api.releaseAuthParameters(p)
	if e := b.api.setRequestedScopes(p, strings.Join(r.Scopes, " ")); e != 0 {
		return signin.Token{}, b.fail("take the scopes", e)
	}
	redirect := r.Redirect
	if redirect == "" {
		redirect = defaultRedirect
	}
	if e := b.api.setRedirectURI(p, redirect); e != 0 {
		return signin.Token{}, b.fail("take the redirect URI", e)
	}
	id, done := wait()
	defer forget(id)
	var async handle
	if e := b.api.signInSilently(p, correlationID(), id, &async); e != 0 {
		return signin.Token{}, b.fail("ask for a token", e)
	}
	defer b.api.releaseAsyncHandle(async)
	var res handle
	select {
	case res = <-done:
	case <-ctx.Done():
		return signin.Token{}, fmt.Errorf("the sign-in broker did not answer: %w", ctx.Err())
	}
	defer b.api.releaseAuthResult(res)
	var e handle
	if x := b.api.resultError(res, &e); x != 0 {
		return signin.Token{}, b.fail("read the answer", x)
	}
	if e != 0 {
		return signin.Token{}, b.fail("sign in", e)
	}
	value, x := b.text(func(n *int32) (string, handle) { return b.api.accessToken(res, n) })
	if x != 0 {
		return signin.Token{}, b.fail("read the token", x)
	}
	var exp int64
	if x := b.api.expiresOn(res, &exp); x != 0 {
		return signin.Token{}, b.fail("read when the token ends", x)
	}
	if value == "" {
		return signin.Token{}, fmt.Errorf("the sign-in broker answered with no token")
	}
	return signin.Token{Value: value, Expires: time.Unix(exp, 0)}, nil
}

// text reads a string, growing the buffer when the library asks for more.
func (b *Broker) text(get func(size *int32) (string, handle)) (string, handle) {
	size := int32(8192)
	for range 3 {
		s, e := get(&size)
		if e == 0 {
			return s, 0
		}
		var st int32
		if b.api.status(e, &st) != 0 || Status(st) != InsufficientBuffer {
			return "", e
		}
		b.api.releaseError(e)
	}
	return get(&size)
}

// fail turns an error handle into an Error and releases it.
func (b *Broker) fail(op string, e handle) error {
	defer b.api.releaseError(e)
	err := &Error{Op: op}
	var st int32
	if b.api.status(e, &st) == 0 {
		err.Status = Status(st)
	}
	b.api.errorCode(e, &err.Code)
	if ctx, x := b.text(func(n *int32) (string, handle) { return b.api.errorContext(e, n) }); x == 0 {
		err.Context = ctx
	} else {
		b.api.releaseError(x)
	}
	return err
}

// The completions waiting on the library, by id. The library calls back on
// a thread of its own.
var (
	waitMu  sync.Mutex
	waiters = map[uintptr]chan handle{}
	nextID  uintptr
)

func wait() (uintptr, <-chan handle) {
	waitMu.Lock()
	defer waitMu.Unlock()
	nextID++
	ch := make(chan handle, 1)
	waiters[nextID] = ch
	return nextID, ch
}

func forget(id uintptr) {
	waitMu.Lock()
	delete(waiters, id)
	waitMu.Unlock()
}

// complete hands a result to its waiter. A result nobody waits for any
// more is released.
func complete(id, result uintptr) {
	waitMu.Lock()
	ch, ok := waiters[id]
	waitMu.Unlock()
	if !ok {
		if opened != nil {
			opened.api.releaseAuthResult(result)
		}
		return
	}
	ch <- result
}

// correlationID is a random UUID, which Microsoft's logs carry for the request.
func correlationID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
