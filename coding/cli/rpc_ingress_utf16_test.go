package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"testing"

	sdkjson "github.com/Pi-in-Go/PiG/extensions/sdk/json"
	"github.com/Pi-in-Go/PiG/internal/jsstring"
)

var rpcIngressUTF16Cases = []struct {
	name, wire, want string
	units            []uint16
}{
	{"empty", `""`, `""`, nil},
	{"ordinary", `"hello"`, `"hello"`, []uint16{'h', 'e', 'l', 'l', 'o'}},
	{"high", `"a\ud800b"`, `"a\ud800b"`, []uint16{'a', 0xd800, 'b'}},
	{"low", `"a\udfffb"`, `"a\udfffb"`, []uint16{'a', 0xdfff, 'b'}},
	{"pair", `"\ud83d\ude00"`, `"😀"`, []uint16{0xd83d, 0xde00}},
	{"replacement", `"a�b"`, `"a�b"`, []uint16{'a', 0xfffd, 'b'}},
	{"literal escape", `"\\ud800"`, `"\\ud800"`, []uint16{'\\', 'u', 'd', '8', '0', '0'}},
	{"mixed", `"😀\ud800é"`, `"😀\ud800é"`, []uint16{0xd83d, 0xde00, 0xd800, 0x00e9}},
}

func TestRPCCommandEnvelopePreservesUTF16AndIDPresence(t *testing.T) {
	for _, tc := range rpcIngressUTF16Cases {
		t.Run(tc.name, func(t *testing.T) {
			line := []byte(`{"type":"steer","id":` + tc.wire + `,"message":` + tc.wire + `}`)
			envelope, err := parseRPCCommand(line)
			if err != nil {
				t.Fatal(err)
			}
			var id string
			if envelope.ID == nil || sdkjson.Unmarshal(envelope.ID, &id) != nil {
				t.Fatalf("explicit request ID = %s, want a string", envelope.ID)
			}
			if got := jsstring.ToUTF16(id); !slices.Equal(got, tc.units) {
				t.Fatalf("id UTF-16=%x, want %x", got, tc.units)
			}
			if string(envelope.Raw) != string(line) {
				t.Fatal("command envelope changed raw command bytes")
			}
		})
	}
	envelope, err := parseRPCCommand([]byte(`{"type":"get_state"}`))
	if err != nil || envelope.ID != nil {
		t.Fatalf("omitted id=%s err=%v", envelope.ID, err)
	}
}

// Capture fields as raw JSON. Decoding them into Go strings with encoding/json would replace the very units these assertions must distinguish.
type rpcIngressWireClient struct {
	t       *testing.T
	stdin   io.WriteCloser
	decoder *json.Decoder
	stderr  *lockedBuffer
}

func (client *rpcIngressWireClient) send(line string) {
	client.t.Helper()
	if _, err := fmt.Fprintln(client.stdin, line); err != nil {
		client.t.Fatal(err)
	}
}

func (client *rpcIngressWireClient) next() map[string]json.RawMessage {
	client.t.Helper()
	var record map[string]json.RawMessage
	if err := client.decoder.Decode(&record); err != nil {
		client.t.Fatalf("RPC record: %v\n%s", err, client.stderr.String())
	}
	return record
}

func (client *rpcIngressWireClient) response(command, id string) map[string]json.RawMessage {
	client.t.Helper()
	for {
		record := client.next()
		if string(record["type"]) != `"response"` || string(record["command"]) != `"`+command+`"` {
			continue
		}
		if string(record["success"]) != "true" {
			client.t.Fatalf("RPC %s failed: %s", command, record["error"])
		}
		if string(record["id"]) != id {
			client.t.Errorf("response id=%s, want %s", record["id"], id)
		}
		return record
	}
}
