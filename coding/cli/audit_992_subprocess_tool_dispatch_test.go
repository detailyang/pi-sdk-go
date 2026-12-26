//go:build !pig_strip_mcp

package cli

// Real-binary probes of how a model-issued call reaches a Node extension tool, found while probing the renderShell
// case of tool-renderer-examples.test.ts (minimal-mode.ts spreads createEditToolDefinition, which carries
// prepareArguments, into its edit override). Each expectation was measured on real Pi 0.99.2 with the same extension
// and an OpenAI-compatible endpoint that streams the same tool calls. The argument member order the same probe found
// (audit-992-codemode-mcp CM3) belongs to another lane and is not asserted here:
//
//   - agent-loop.ts:707-716 (prepareToolCall) runs tool.prepareArguments before validateToolArguments, so a legacy
//     argument shape is rewritten before the schema check. Pi answers "prepared:hello".
//   - agent-loop.ts:586-647 (executeToolCallsParallel) starts every prepared call through Promise.all(map) in source
//     order, so each execute's synchronous prefix runs in call order. Pi answers start#1..start#N in source order.
const auditDispatchExtension = `let started = 0;
export default function (pi) {
  pi.registerTool({
    name: "audit_prepared", label: "audit_prepared", description: "Echo text",
    parameters: { type: "object", required: ["text"], properties: { text: { type: "string" } } },
    prepareArguments: (args) => (args && typeof args.legacy === "string" ? { text: args.legacy } : args),
    async execute(_id, params) { return { content: [{ type: "text", text: "prepared:" + params.text }], details: {} }; },
  });
  pi.registerTool({
    name: "audit_order", label: "audit_order", description: "Report the start order and the arguments",
    parameters: { type: "object", properties: { zeta: { type: "string" }, alpha: { type: "string" } } },
    async execute(_id, params) { started += 1; return { content: [{ type: "text", text: "start#" + started + " " + JSON.stringify(params) }], details: {} }; },
  });
}
`
