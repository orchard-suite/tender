//go:build darwin && cgo

package identity

import (
	"context"
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.step.sm/crypto/kms/apiv1"
	"go.step.sm/crypto/kms/mackms"

	"github.com/orchard-suite/tender/internal/testpki"
)

// TestKeychainRoundTrip makes a key in the login keychain, keeps a
// certificate beside it, finds it again by issuer, signs with it, and
// removes both. It changes the person's keychain, so it runs only with
// TENDER_KEYCHAIN_TEST=1.
func TestKeychainRoundTrip(t *testing.T) {
	if os.Getenv("TENDER_KEYCHAIN_TEST") != "1" {
		t.Skip("set TENDER_KEYCHAIN_TEST=1 to use the login keychain")
	}
	s, err := osStore()
	if err != nil {
		t.Fatal(err)
	}
	ref, signer, err := s.CreateKey()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("key: %s", ref)
	km, _ := mackms.New(context.Background(), apiv1.Options{})
	t.Cleanup(func() {
		if err := km.DeleteKey(&apiv1.DeleteKeyRequest{Name: ref}); err != nil {
			t.Errorf("delete key: %v", err)
		}
	})

	pki := testpki.New(t)
	leaf := pki.Device(t, signer.Public(), "tender-keychain-test", "user@example.com", time.Now().Add(-time.Minute), time.Now().Add(time.Hour))
	if err := s.Install(ref, []*x509.Certificate{leaf, pki.Intermediate}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Remove(leaf); err != nil {
			t.Errorf("remove leaf: %v", err)
		}
		if err := s.Remove(pki.Intermediate); err != nil {
			t.Errorf("remove intermediate: %v", err)
		}
	})

	id, err := loadStore("CN=Example Devices Issuing CA", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if id.Leaf().SerialNumber.Cmp(leaf.SerialNumber) != 0 {
		t.Fatalf("found serial %v, want %v", id.Leaf().SerialNumber, leaf.SerialNumber)
	}
	if len(id.Chain) != 2 {
		t.Errorf("chain has %d certificates, want leaf and intermediate", len(id.Chain))
	}
	if !samePublicKey(id.Signer.Public(), signer.Public()) {
		t.Error("the keychain opened another key")
	}
	if _, err := id.Signer.Sign(nil, make([]byte, 32), crypto.SHA256); err != nil {
		t.Errorf("sign: %v", err)
	}
}

// TestKeychainKeyTenderMayNotUseFailsWithoutAsking puts an identity in a
// keychain of its own whose key lets only Apple's security tool use it, the
// way a key device management installs leaves Tender out. Using it must
// fail at once; with the keychain's dialogs on, it would wait on a password
// prompt. It changes the person's keychain search list for its
// run, so it runs only with TENDER_KEYCHAIN_TEST=1.
func TestKeychainKeyTenderMayNotUseFailsWithoutAsking(t *testing.T) {
	if os.Getenv("TENDER_KEYCHAIN_TEST") != "1" {
		t.Skip("set TENDER_KEYCHAIN_TEST=1 to use the keychain")
	}
	dir := t.TempDir()
	kc := filepath.Join(dir, "tender-test.keychain-db")
	run(t, "create-keychain", "-p", "test", kc)
	t.Cleanup(func() { _ = exec.Command("/usr/bin/security", "delete-keychain", kc).Run() })
	run(t, "unlock-keychain", "-p", "test", kc)
	list := keychainList(t)
	run(t, append([]string{"list-keychains", "-d", "user", "-s", kc}, list...)...)
	t.Cleanup(func() {
		_ = exec.Command("/usr/bin/security", append([]string{"list-keychains", "-d", "user", "-s"}, list...)...).Run()
	})

	key := testpki.Key(t)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(dir, "device.key")
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	pki := testpki.New(t)
	leaf := pki.Device(t, key.Public(), "tender-acl-test", "user@example.com", time.Now().Add(-time.Minute), time.Now().Add(time.Hour))
	certFile := filepath.Join(dir, "device.crt")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	p12 := filepath.Join(dir, "device.p12")
	if out, err := exec.Command("openssl", "pkcs12", "-export", "-legacy", "-inkey", keyFile, "-in", certFile, "-out", p12, "-passout", "pass:test").CombinedOutput(); err != nil {
		t.Skipf("openssl pkcs12: %v: %s", err, out)
	}
	// With no -T, the key's access list names only the importing tool.
	run(t, "import", p12, "-k", kc, "-P", "test")

	// The keychain may refuse when Tender opens the key or when it signs;
	// either way it must answer at once.
	done := make(chan error, 1)
	go func() {
		id, err := loadStore("CN=Example Devices Issuing CA", time.Now())
		if err == nil {
			_, err = id.Signer.Sign(nil, make([]byte, 32), crypto.SHA256)
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("signed with a key whose access list leaves Tender out")
		}
		t.Logf("refused: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("signing waited on a keychain prompt")
	}
}

func run(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("/usr/bin/security", args...).CombinedOutput(); err != nil {
		t.Fatalf("security %s: %v: %s", strings.Join(args, " "), err, out)
	}
}

func keychainList(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("/usr/bin/security", "list-keychains", "-d", "user").Output()
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, f := range strings.Fields(string(out)) {
		list = append(list, strings.Trim(f, `"`))
	}
	return list
}
