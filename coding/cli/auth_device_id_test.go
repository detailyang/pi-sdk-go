package cli

import (
	"errors"

	"github.com/Pi-in-Go/PiG/ai"
)

// deviceIDRecorder is an OAuth provider whose login records the device ID its callbacks offer.
type deviceIDRecorder struct {
	ai.OAuthProviderInterface
	got string
}

func (p *deviceIDRecorder) Login(callbacks ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error) {
	if callbacks.GetDeviceID != nil {
		p.got = callbacks.GetDeviceID()
	}
	return ai.OAuthCredentials{}, nil
}

// idRecordingProvider is a registered OAuth provider that records the device ID its login is offered.
type idRecordingProvider struct {
	id  string
	got *string
}

func (p idRecordingProvider) ID() string               { return p.id }
func (p idRecordingProvider) Name() string             { return p.id }
func (p idRecordingProvider) UsesCallbackServer() bool { return false }
func (p idRecordingProvider) Login(cb ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error) {
	if cb.GetDeviceID != nil {
		*p.got = cb.GetDeviceID()
	}
	return ai.OAuthCredentials{Access: "token", Expires: 4102444800000}, nil
}
func (p idRecordingProvider) RefreshToken(ai.OAuthCredentials) (ai.OAuthCredentials, error) {
	return ai.OAuthCredentials{}, errors.New("unused")
}
func (p idRecordingProvider) GetAPIKey(c ai.OAuthCredentials) string { return c.Access }
