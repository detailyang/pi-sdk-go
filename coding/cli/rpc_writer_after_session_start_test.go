package cli

func isWriterReadyStatus(record rpcRecord) bool {
	return record["type"] == "extension_ui_request" && record["method"] == "setStatus" && record["statusText"] == "writer: ready"
}

func countWriterReadyStatus(log []rpcRecord) int {
	n := 0
	for _, record := range log {
		if isWriterReadyStatus(record) {
			n++
		}
	}
	return n
}

func countEntryAppended(log []rpcRecord, customType string) int {
	n := 0
	for _, record := range log {
		if entry, _ := record["entry"].(map[string]any); record["type"] == "entry_appended" && entry["customType"] == customType {
			n++
		}
	}
	return n
}

func countSessionInfoChanged(log []rpcRecord, name string) int {
	n := 0
	for _, record := range log {
		if record["type"] == "session_info_changed" && record["name"] == name {
			n++
		}
	}
	return n
}
