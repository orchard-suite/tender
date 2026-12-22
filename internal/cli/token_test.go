package cli

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orchard-suite/tender/internal/config"
	"github.com/orchard-suite/tender/internal/signin"
)

type fakeBroker struct{ got signin.Request }

func (f *fakeBroker) Token(_ context.Context, r signin.Request) (signin.Token, error) {
	f.got = r
	return signin.Token{Value: "eyJ.token.sig", Expires: time.Unix(2000000000, 0)}, nil
}

func tokenEnv(t *testing.T, machine string) (*env, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	var out, logs bytes.Buffer
	e := &env{
		paths: config.Paths{Config: filepath.Join(dir, "person.yaml"), Machine: filepath.Join(dir, "machine.yaml"), State: dir, Logs: dir},
		log:   slog.New(slog.NewJSONHandler(&logs, nil)),
		out:   &out,
		now:   time.Now,
	}
	if machine != "" {
		if err := os.WriteFile(e.paths.Machine, []byte(machine), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return e, &out, &logs
}

func TestTokenPrintsOnlyTheToken(t *testing.T) {
	f := &fakeBroker{}
	old := openBroker
	openBroker = func(string) (signin.Broker, error) { return f, nil }
	t.Cleanup(func() { openBroker = old })
	e, out, logs := tokenEnv(t, `
signin:
  authority: https://login.example.com/acme
  client: c
  services: {gateway: "api://gateway.example.com/.default"}
`)
	if err := cmdToken(context.Background(), e, []string{"gateway"}); err != nil {
		t.Fatal(err)
	}
	if out.String() != "eyJ.token.sig\n" {
		t.Errorf("out = %q, want the token alone", out.String())
	}
	if f.got.Client != "c" || f.got.Authority != "https://login.example.com/acme" || len(f.got.Scopes) != 1 || f.got.Scopes[0] != "api://gateway.example.com/.default" {
		t.Errorf("asked %+v", f.got)
	}
	if strings.Contains(logs.String(), "eyJ") || !strings.Contains(logs.String(), `"service":"gateway"`) {
		t.Errorf("the log names the service and never the token: %s", logs.String())
	}
}

func TestTokenRefusals(t *testing.T) {
	old := openBroker
	openBroker = func(string) (signin.Broker, error) { t.Fatal("the broker opened"); return nil, nil }
	t.Cleanup(func() { openBroker = old })
	e, _, _ := tokenEnv(t, "")
	if err := cmdToken(context.Background(), e, []string{"gateway"}); err == nil || !strings.Contains(err.Error(), "no signin") {
		t.Errorf("with no signin: %v", err)
	}
	e, _, _ = tokenEnv(t, "signin: {authority: https://login.example.com/acme, client: c, services: {hub: x}}\n")
	if err := cmdToken(context.Background(), e, []string{"gateway"}); err == nil || !strings.Contains(err.Error(), "it names hub") {
		t.Errorf("an unknown service: %v", err)
	}
	if err := cmdToken(context.Background(), e, nil); err == nil {
		t.Error("no service named")
	}
}
