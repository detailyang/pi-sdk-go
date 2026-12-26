package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
)

type testExternalOAuthStore struct {
	stored  ai.OAuthCredentials
	deleted bool
}

type testExternalOAuthProvider struct {
	store *testExternalOAuthStore
}

func (p testExternalOAuthProvider) ID() string               { return "external-store-test" }
func (p testExternalOAuthProvider) Name() string             { return "External Store Test" }
func (p testExternalOAuthProvider) UsesCallbackServer() bool { return false }
func (p testExternalOAuthProvider) Login(ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error) {
	return ai.OAuthCredentials{Access: "external-secret", Expires: 4102444800000}, nil
}
func (p testExternalOAuthProvider) RefreshToken(ai.OAuthCredentials) (ai.OAuthCredentials, error) {
	return ai.OAuthCredentials{}, errors.New("not implemented")
}
func (p testExternalOAuthProvider) GetAPIKey(creds ai.OAuthCredentials) string { return creds.Access }
func (p testExternalOAuthProvider) OAuthCredentialStatus() (ai.OAuthCredentialStatus, bool) {
	if p.store.stored.Access == "" {
		return ai.OAuthCredentialStatus{}, false
	}
	return ai.OAuthCredentialStatus{AuthType: "oauth", Source: "test-store"}, true
}
func (p testExternalOAuthProvider) StoreOAuthCredentials(creds ai.OAuthCredentials) (string, error) {
	p.store.stored = creds
	return "/external/credentials.json", nil
}
func (p testExternalOAuthProvider) DeleteOAuthCredentials() (bool, error) {
	existed := p.store.stored.Access != ""
	p.store.stored = ai.OAuthCredentials{}
	p.store.deleted = true
	return existed, nil
}

func captureWithStdin(t *testing.T, stdin string, fn func() int) (stdout, stderr string, code int) {
	t.Helper()
	oldStdout := os.Stdout
	oldStderr := os.Stderr
	oldStdin := os.Stdin
	rOut, wOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	rErr, wErr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	rIn, wIn, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wIn.WriteString(stdin); err != nil {
		t.Fatal(err)
	}
	_ = wIn.Close()
	os.Stdout = wOut
	os.Stderr = wErr
	os.Stdin = rIn
	defer func() {
		os.Stdout = oldStdout
		os.Stderr = oldStderr
		os.Stdin = oldStdin
	}()

	outDone := drainPipe(rOut)
	errDone := drainPipe(rErr)
	code = fn()
	_ = wOut.Close()
	_ = wErr.Close()
	out := <-outDone
	if out.err != nil {
		t.Fatal(out.err)
	}
	errOutput := <-errDone
	if errOutput.err != nil {
		t.Fatal(errOutput.err)
	}
	_ = rOut.Close()
	_ = rErr.Close()
	_ = rIn.Close()
	return string(out.data), string(errOutput.data), code
}

func writeAuthContributionFixture(t *testing.T, root string) {
	t.Helper()
	fixtureSource, err := filepath.Abs(filepath.Join("..", "..", "coding", "extension", "host", "subprocess", "testdata", "sdk-fixture", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	sdkRoot, err := filepath.Abs(filepath.Join("..", "..", "extensions", "sdk"))
	if err != nil {
		t.Fatal(err)
	}
	mainSource, err := os.ReadFile(fixtureSource)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), mainSource, 0o644); err != nil {
		t.Fatal(err)
	}
	goMod := fmt.Sprintf("module example.com/auth-contribution-fixture\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.0.0\n\nreplace github.com/Pi-in-Go/PiG/extensions/sdk => %s\n", sdkRoot)
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

}

// lockHoldingLoginProvider's login takes the auth store's lock as another process would, as it returns its credential, and releases it after hold.
type lockHoldingLoginProvider struct {
	lockDir  string
	hold     time.Duration
	released chan error
}

func (lockHoldingLoginProvider) ID() string               { return "lock-holding-login" }
func (lockHoldingLoginProvider) Name() string             { return "Lock Holding Login" }
func (lockHoldingLoginProvider) UsesCallbackServer() bool { return false }
func (p lockHoldingLoginProvider) Login(ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error) {
	if err := os.Mkdir(p.lockDir, 0o777); err != nil {
		return ai.OAuthCredentials{}, err
	}
	go func() {
		time.Sleep(p.hold)
		p.released <- os.Remove(p.lockDir)
	}()
	return ai.OAuthCredentials{Access: "access", Refresh: "held-refresh", Expires: time.Now().Add(time.Hour).UnixMilli()}, nil
}
func (lockHoldingLoginProvider) RefreshToken(creds ai.OAuthCredentials) (ai.OAuthCredentials, error) {
	return creds, nil
}
func (lockHoldingLoginProvider) GetAPIKey(creds ai.OAuthCredentials) string { return creds.Access }
