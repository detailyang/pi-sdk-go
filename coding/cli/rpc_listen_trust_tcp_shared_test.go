//go:build unix

package cli

const trustProbeExtension = `export default function (pi) {
  pi.registerCommand("trust-probe", { description: "present only when the project's extensions load", handler: async () => {} });
}
`

// listenCommandNames is the names get_commands lists in a session.
func listenCommandNames(p *rpcProcess, id string) []string {
	p.t.Helper()
	response := requestResponse(p, id, "get_commands")
	data, _ := response["data"].(map[string]any)
	list, _ := data["commands"].([]any)
	var names []string
	for _, item := range list {
		if command, ok := item.(map[string]any); ok {
			if name, ok := command["name"].(string); ok {
				names = append(names, name)
			}
		}
	}
	return names
}
