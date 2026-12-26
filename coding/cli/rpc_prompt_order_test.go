package cli

// awaitBatchPromptOrder records the responses and run events up to the first agent_end, and p2's error.
func awaitBatchPromptOrder(p *rpcProcess) (order []string, rejected string) {
	p.await("the run's end", func(record rpcRecord) bool {
		switch record["type"] {
		case "response":
			order = append(order, record["id"].(string))
			if record["id"] == "p2" && record["success"] == false {
				rejected, _ = record["error"].(string)
			}
		case "agent_start", "agent_end":
			order = append(order, record["type"].(string))
		}
		return record["type"] == "agent_end"
	})
	return order, rejected
}
