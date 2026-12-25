// SPDX-License-Identifier: MIT

package codingagent

import "github.com/Pi-in-Go/PiG/ai"

// Env is the environment NewModelRegistryWithEnv gave the registry, nil for the process environment. The caller must not change it.
// pig additive (D671).
func (r *ModelRegistry) Env() map[string]string { return r.env }

// authContext is where provider authentication reads the environment.
func (r *ModelRegistry) authContext() ai.AuthContext { return ai.ProviderAuthContextFor(r.env) }
