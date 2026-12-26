package cli

import (
	"errors"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// callbackLoginProvider is an OAuth provider whose Login is the test's function, so a test decides which callbacks the flow calls and what it does with
// their answers.
type callbackLoginProvider struct {
	id    string
	login func(ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error)
}

func (p callbackLoginProvider) ID() string               { return p.id }
func (p callbackLoginProvider) Name() string             { return p.id }
func (p callbackLoginProvider) UsesCallbackServer() bool { return false }
func (p callbackLoginProvider) Login(callbacks ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error) {
	return p.login(callbacks)
}
func (p callbackLoginProvider) RefreshToken(ai.OAuthCredentials) (ai.OAuthCredentials, error) {
	return ai.OAuthCredentials{}, errors.New("unused")
}
func (p callbackLoginProvider) GetAPIKey(creds ai.OAuthCredentials) string { return creds.Access }

// failingStoreLoginProvider keeps its credential in a store of its own that refuses the write.
type failingStoreLoginProvider struct{ callbackLoginProvider }

func (failingStoreLoginProvider) OAuthCredentialStatus() (ai.OAuthCredentialStatus, bool) {
	return ai.OAuthCredentialStatus{}, false
}
func (failingStoreLoginProvider) StoreOAuthCredentials(ai.OAuthCredentials) (string, error) {
	return "", errors.New("store refused the credential")
}
func (failingStoreLoginProvider) DeleteOAuthCredentials() (bool, error) { return false, nil }

func registerLoginProvider(t *testing.T, provider ai.OAuthProviderInterface) {
	t.Helper()
	ai.RegisterOAuthProvider(provider.ID(), provider)
	t.Cleanup(func() { ai.UnregisterOAuthProvider(provider.ID()) })
}

func loggedIn(ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error) {
	return ai.OAuthCredentials{Access: "token", Refresh: "refresh", Expires: 4102444800000}, nil
}
