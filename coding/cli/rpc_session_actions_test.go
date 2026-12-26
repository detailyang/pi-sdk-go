package cli

func assistantMessageEndText(record rpcRecord) (string, bool) {
	message, _ := record["message"].(map[string]any)
	if record["type"] != "message_end" || message["role"] != "assistant" {
		return "", false
	}
	text := ""
	content, _ := message["content"].([]any)
	for _, block := range content {
		if block, ok := block.(map[string]any); ok && block["type"] == "text" {
			text += block["text"].(string)
		}
	}
	return text, true
}
