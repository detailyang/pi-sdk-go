package cli

// pi: packages/coding-agent/src/cli/auth-login.ts

// Ports packages/coding-agent/test/auth-login.test.ts and, with auth_logout_test.go, the shared model-runtime setup. Expected texts name the command `pig`
// where Pi's name `pi` (D2).

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
)

const authLoginTestProviderID = "login-test"

// scriptedTerminal answers prompts in order; Secret and Question share one answer queue.
type scriptedTerminal struct {
	interactive bool
	answers     []string
	lines       []string
	errors      []string
	questions   []string
	opened      []string
	// question replaces the answer queue for Question when set.
	question func(ctx context.Context, message string) (string, error)
}

func newScriptedTerminal(answers ...string) *scriptedTerminal {
	return &scriptedTerminal{interactive: true, answers: answers}
}

func (t *scriptedTerminal) Interactive() bool  { return t.interactive }
func (t *scriptedTerminal) Write(line string)  { t.lines = append(t.lines, line) }
func (t *scriptedTerminal) Error(line string)  { t.errors = append(t.errors, line) }
func (t *scriptedTerminal) OpenURL(url string) { t.opened = append(t.opened, url) }
func (t *scriptedTerminal) answer(ctx context.Context, message string) (string, error) {
	t.questions = append(t.questions, message)
	if ctx.Err() != nil {
		return "", errLoginCancelled
	}
	if len(t.answers) == 0 {
		return "", errors.New("Unexpected prompt: " + message)
	}
	next := t.answers[0]
	t.answers = t.answers[1:]
	return next, nil
}
func (t *scriptedTerminal) Question(ctx context.Context, message string) (string, error) {
	if t.question != nil {
		return t.question(ctx, message)
	}
	return t.answer(ctx, message)
}
func (t *scriptedTerminal) Secret(ctx context.Context, message string) (string, error) {
	return t.answer(ctx, message)
}

func (t *scriptedTerminal) contains(line string) bool { return slices.Contains(t.lines, line) }

func authTestProvider(auth ai.ProviderAuth, id string) *ai.ModelsProvider {
	return &ai.ModelsProvider{ID: id, Name: "Login Test", Auth: auth, GetModels: func() ([]*ai.Model, error) { return nil, nil }}
}

func authTestRuntime(t *testing.T, credentials map[string]ai.Credential, providers ...*ai.ModelsProvider) (*coding.ModelRuntime, *ai.InMemoryAuthStorage) {
	t.Helper()
	store := ai.NewInMemoryAuthStorage(credentials)
	var noModelsPath *string
	runtime, err := coding.CreateModelRuntime(t.Context(), coding.CreateModelRuntimeOptions{
		Credentials: store, ModelsPath: &noModelsPath, ModelsStore: ai.NewInMemoryModelsStore(), RefreshOnCreate: new(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.Close)
	for _, provider := range providers {
		if err := runtime.RegisterNativeProvider(provider); err != nil {
			t.Fatal(err)
		}
	}
	return runtime, store
}

func oauthResult(access string) ai.Credential {
	return ai.Credential{Type: ai.CredentialOAuth, Access: access, Refresh: "refresh", Expires: time.Now().Add(time.Hour).UnixMilli()}
}

func bothMethods() ai.ProviderAuth {
	return ai.ProviderAuth{
		OAuth: &ai.OAuthAuth{
			Name: "Login Test account",
			Login: func(ctx context.Context, interaction ai.AuthInteraction, _ ai.LoginOptions) (ai.Credential, error) {
				method, err := interaction.Prompt(ctx, ai.AuthSelectPrompt{Message: "Sign in to Login Test:", Options: []ai.AuthSelectOption{
					{ID: "browser", Label: "Sign in with browser"}, {ID: "device", Label: "Sign in with device code"},
				}})
				if err != nil {
					return ai.Credential{}, err
				}
				if method == "device" {
					interaction.Notify(ai.AuthDeviceCodeEvent{UserCode: "ABCD-1234", VerificationURI: "https://example.test/device"})
					return oauthResult("access-device"), nil
				}
				interaction.Notify(ai.AuthURLEvent{URL: "https://example.test/authorize", Instructions: "Finish in the browser"})
				code, err := interaction.Prompt(ctx, ai.AuthManualCodePrompt{Message: "Paste the code"})
				if err != nil {
					return ai.Credential{}, err
				}
				return oauthResult("access-" + code), nil
			},
			Refresh: func(_ context.Context, credential ai.Credential) (ai.Credential, error) { return credential, nil },
			ToAuth: func(credential ai.Credential) (ai.ModelAuth, error) {
				return ai.ModelAuth{APIKey: credential.Access}, nil
			},
		},
		APIKey: apiKeyOnly().APIKey,
	}
}

func apiKeyOnly() ai.ProviderAuth {
	return ai.ProviderAuth{APIKey: &ai.APIKeyAuth{
		Name: "Login Test API key",
		Login: func(ctx context.Context, interaction ai.AuthInteraction) (ai.Credential, error) {
			key, err := interaction.Prompt(ctx, ai.AuthSecretPrompt{Message: "Enter Login Test API key"})
			return ai.Credential{Type: ai.CredentialAPIKey, Key: key}, err
		},
		Resolve: func(context.Context, ai.APIKeyAuthInput) (*ai.AuthResult, error) { return nil, nil },
	}}
}

func oauthOnly(login func(context.Context, ai.AuthInteraction, ai.LoginOptions) (ai.Credential, error)) ai.ProviderAuth {
	auth := bothMethods().OAuth
	copied := *auth
	copied.Login = login
	return ai.ProviderAuth{OAuth: &copied}
}

func readStoredCredential(t *testing.T, store *ai.InMemoryAuthStorage, id string) *ai.Credential {
	t.Helper()
	credential, err := store.Read(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return credential
}

const nonexistentAgentDir = "/nonexistent-agent-dir"

func threeMethodSelect(ctx context.Context, interaction ai.AuthInteraction) (string, error) {
	return interaction.Prompt(ctx, ai.AuthSelectPrompt{Message: "Sign in to Login Test:", Options: []ai.AuthSelectOption{
		{ID: "browser", Label: "Browser"}, {ID: "device", Label: "Device code"}, {ID: "copy", Label: "Copy code"},
	}})
}

// loginRuntimeOverride wraps a runtime to replace its Login or Refresh, as Pi's tests spy on modelRuntime.
type loginRuntimeOverride struct {
	AuthLoginRuntime
	login   func(context.Context, string, ai.AuthType, ai.AuthInteraction, ...ai.LoginOptions) (ai.Credential, error)
	refresh func(context.Context, ...ai.ModelsRefreshOptions) ai.ModelsRefreshResult
}

func (o loginRuntimeOverride) Login(ctx context.Context, id string, kind ai.AuthType, interaction ai.AuthInteraction, options ...ai.LoginOptions) (ai.Credential, error) {
	if o.login != nil {
		return o.login(ctx, id, kind, interaction, options...)
	}
	return o.AuthLoginRuntime.Login(ctx, id, kind, interaction, options...)
}

func (o loginRuntimeOverride) Refresh(ctx context.Context, options ...ai.ModelsRefreshOptions) ai.ModelsRefreshResult {
	if o.refresh != nil {
		return o.refresh(ctx, options...)
	}
	return o.AuthLoginRuntime.Refresh(ctx, options...)
}
