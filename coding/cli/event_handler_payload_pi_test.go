package cli

// eventHandlerPayloadProbe registers two handlers of one event of one extension: the first writes a sentinel into a message object nested in the event, the second
// logs what it reads from the same place.
const eventHandlerPayloadProbe = `import { appendFileSync } from "node:fs";
export default function (pi) {
  pi.on("turn_end", async (event) => {
    event.context.contextMessages[0].sentinel = "WRITTEN-BY-THE-FIRST-HANDLER";
  });
  pi.on("turn_end", async (event) => {
    appendFileSync(process.env.PAYLOAD_PROBE_LOG, "second:" + String(event.context.contextMessages[0].sentinel) + "\n");
  });
}
`
