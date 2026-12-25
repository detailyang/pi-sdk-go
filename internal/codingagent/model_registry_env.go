// SPDX-License-Identifier: MIT

package codingagent

import "github.com/Pi-in-Go/PiG/ai"

// SetEnv gives the registry the environment of an embedded session: provider credentials, configuration values and
// request settings read it before the process environment. Call it before the registry is shared.
// pig additive (D671): Pi has one session per process and reads process.env.
func (r *ModelRegistry) SetEnv(env map[string]string) {
	r.mu.Lock()
	r.env = env
	r.mu.Unlock()
}

// Env is the environment SetEnv gave the registry, nil for the process environment. The caller must not change it.
func (r *ModelRegistry) Env() map[string]string { return r.env }

// authContext is where provider authentication reads the environment.
func (r *ModelRegistry) authContext() ai.AuthContext { return ai.ProviderAuthContextFor(r.env) }
