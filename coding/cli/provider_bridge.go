package cli

import (
	"encoding/json"
	"sync"
)

// providerBridgeRequest is one line of the provider bridge's input. Type "stream" starts the stream named by ID; "cancel" aborts it.
type providerBridgeRequest struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Simple  bool            `json:"simple,omitempty"`
	Model   map[string]any  `json:"model,omitempty"` //portlint:allow emptydrop request lines are only decoded here (the caller writes them); PiG never encodes this type
	Request json.RawMessage `json:"request,omitempty"`
	// OnPayload, OnResponse and TransformHeaders name the callbacks the caller holds. The bridge calls them with a "callback" reply and waits for the "callbackResult" request that carries CallbackID.
	OnPayload        bool            `json:"onPayload,omitempty"`
	OnResponse       bool            `json:"onResponse,omitempty"`
	TransformHeaders bool            `json:"transformHeaders,omitempty"`
	CallbackID       int             `json:"callbackId,omitempty"`
	Result           json.RawMessage `json:"result,omitempty"`
	Failure          string          `json:"failure,omitempty"`
	// Op and SessionID belong to a one-way "codexWebSocket" line: Op "close" closes the session's cached connections, "reset" clears its counters and SSE-fallback flag; no SessionID means every session.
	Op        string `json:"op,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
}

// providerBridgeReply is one line of its output: an "event" per provider event in order, then exactly one "result" (the final message) or "error" (the stream could not start or the
// request is invalid) for the same ID. A "callback" reply asks the caller to run one of its callbacks (Callback, CallbackID, Value); the stream waits for the answer.
type providerBridgeReply struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Event      any    `json:"event,omitempty"`
	Result     any    `json:"result,omitempty"`
	Error      string `json:"error,omitempty"`
	Callback   string `json:"callback,omitempty"`
	CallbackID int    `json:"callbackId,omitempty"`
	Value      any    `json:"value,omitempty"`
	// SessionID and Stats are those of a "codexStats" push (the session's counters changed; no Stats: they were cleared; no SessionID with no Stats: every session's were).
	SessionID string          `json:"sessionId,omitempty"`
	Stats     *codexStatsWire `json:"stats,omitempty"`
}

// codexStatsWire is Pi's OpenAICodexWebSocketDebugStats as JSON: the ten counters always; lastDeltaInputItems and lastPreviousResponseId on a delta request, lastWebSocketError after a failure,
// websocketFallbackActive once a failure or an SSE fallback was recorded (Pi assigns them only then). The helper rebuilds Pi's object, members that Pi leaves `undefined` included.
type codexStatsWire struct {
	Requests                int     `json:"requests"`
	ConnectionsCreated      int     `json:"connectionsCreated"`
	ConnectionsReused       int     `json:"connectionsReused"`
	CachedContextRequests   int     `json:"cachedContextRequests"`
	StoreTrueRequests       int     `json:"storeTrueRequests"`
	FullContextRequests     int     `json:"fullContextRequests"`
	DeltaRequests           int     `json:"deltaRequests"`
	LastInputItems          int     `json:"lastInputItems"`
	LastDeltaInputItems     *int    `json:"lastDeltaInputItems,omitempty"`    //portlint:allow emptydrop an absent member is Pi's unset member
	LastPreviousResponseID  *string `json:"lastPreviousResponseId,omitempty"` //portlint:allow emptydrop an absent member is Pi's unset member
	WebSocketFailures       int     `json:"websocketFailures"`
	SSEFallbacks            int     `json:"sseFallbacks"`
	WebSocketFallbackActive *bool   `json:"websocketFallbackActive,omitempty"` //portlint:allow emptydrop an absent member is Pi's unset member
	LastWebSocketError      *string `json:"lastWebSocketError,omitempty"`      //portlint:allow emptydrop an absent member is Pi's unset member
}

// bridgeCallbacks matches callback answers to the callbacks waiting for them.
type bridgeCallbacks struct {
	mu      sync.Mutex
	next    int
	waiting map[string]chan providerBridgeRequest
}
