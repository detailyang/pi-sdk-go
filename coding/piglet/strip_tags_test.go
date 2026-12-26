package piglet

import (
	"bufio"
	"os"
	"regexp"
	"strings"
)

var stripTagPattern = regexp.MustCompile(`(!?)(pig_strip_[A-Za-z0-9_]+)`)

func buildConstraint(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "//go:build ") {
			return line, nil
		}
		if strings.HasPrefix(line, "package ") {
			return "", nil
		}
	}
	return "", scanner.Err()
}
