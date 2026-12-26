package cli

import (
	"net/http"
)

type loginCommand string

const (
	authLogin  loginCommand = "login"
	authLogout loginCommand = "logout"
)

type loginCLIOptions struct {
	command  loginCommand
	provider string
	help     bool
	list     bool
	json     bool
	noInput  bool
	invalid  string
}

type authTargetListOutput struct {
	Targets     []authTargetItem           `json:"targets"`
	Diagnostics []authInspectionDiagnostic `json:"diagnostics,omitempty"`
}

type authTargetItem struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	CallbackServer bool   `json:"callbackServer"`
}

type authRoundTripperFunc func(*http.Request) (*http.Response, error)
