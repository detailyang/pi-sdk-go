package cli

// pi: packages/coding-agent/src/modes/json-event.ts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Pi-in-Go/PiG/agent"
)

type printModeJSONMarshaler func() ([]byte, error)

func (marshal printModeJSONMarshaler) MarshalJSON() ([]byte, error) { return marshal() }

func printModeHasAssistantEntry(dir string) (bool, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, file := range files {
		if file.IsDir() || filepath.Ext(file.Name()) != ".jsonl" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil {
			return false, err
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		for {
			var entry struct {
				Type    string
				Message struct{ Role string }
			}
			if err := decoder.Decode(&entry); err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				return false, fmt.Errorf("decode persisted print event: %w", err)
			}
			if entry.Type == "message" && entry.Message.Role == agent.RoleAssistant {
				return true, nil
			}
		}
	}
	return false, nil
}
