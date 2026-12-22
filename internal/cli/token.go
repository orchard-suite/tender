package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/orchard-suite/tender/internal/signin"
	"github.com/orchard-suite/tender/internal/signin/msalruntime"
)

// openBroker opens the operating system's sign-in broker, keeping its
// library under dir.
var openBroker = func(dir string) (signin.Broker, error) {
	b, err := msalruntime.Open(dir)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// cmdToken prints the person's token for a service the config names, from
// the operating system's sign-in broker, for a program on this machine to
// send as the person. It prints the token alone, so a credential helper can
// take its output whole.
func cmdToken(ctx context.Context, e *env, args []string) error {
	fs := flag.NewFlagSet("token", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: tender token <service>")
	}
	service := fs.Arg(0)
	cfg, err := e.loadConfig()
	if err != nil {
		return err
	}
	in := cfg.SignIn
	if !in.Set() {
		return errors.New("tender.yaml names no signin")
	}
	scopes, ok := in.Scopes(service)
	if !ok {
		names := make([]string, 0, len(in.Services))
		for n := range in.Services {
			names = append(names, n)
		}
		sort.Strings(names)
		return fmt.Errorf("signin names no service %q; it names %s", service, strings.Join(names, ", "))
	}
	b, err := openBroker(e.paths.State)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	start := e.now()
	tok, err := b.Token(ctx, signin.Request{Authority: in.Authority, Client: in.Client, Redirect: in.Redirect, Scopes: scopes})
	if err != nil {
		return err
	}
	e.log.Info("token", "service", service, "expires", tok.Expires.UTC().Format(time.RFC3339), "took_ms", e.now().Sub(start).Milliseconds())
	_, err = fmt.Fprintln(e.out, tok.Value)
	return err
}
