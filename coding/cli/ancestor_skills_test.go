package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func BenchmarkCollectAncestorSkillInputs(b *testing.B) {
	for _, count := range []int{0, 16, 128} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			root := b.TempDir()
			cwd := filepath.Join(root, "nested")
			if err := os.MkdirAll(cwd, 0o700); err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: unused\n"), 0o600); err != nil {
				b.Fatal(err)
			}
			for i := range count {
				file := filepath.Join(root, ".agents", "skills", fmt.Sprintf("skill-%03d", i), "SKILL.md")
				if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
					b.Fatal(err)
				}
				if err := os.WriteFile(file, []byte("---\ndescription: ancestor skill\n---\n"), 0o600); err != nil {
					b.Fatal(err)
				}
			}
			explicit := filepath.Join(b.TempDir(), "SKILL.md")
			if err := os.WriteFile(explicit, []byte("---\nname: explicit\ndescription: explicit skill\n---\n"), 0o600); err != nil {
				b.Fatal(err)
			}
			agentDir := b.TempDir()
			sm := codingagent.NewSettingsManager(cwd, agentDir)
			scopes := []string{"workspace"}
			flags := Args{Skills: []string{explicit}}
			b.ReportAllocs()
			for b.Loop() {
				got := collectSkillInputs(cwd, agentDir, sm, flags, &scopes)
				if len(got) != count+1 || got[len(got)-1] != explicit {
					b.Fatalf("skill inputs = %v", got)
				}
			}
		})
	}
}
