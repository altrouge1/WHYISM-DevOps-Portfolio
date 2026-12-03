package main

import (
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func captureOutput(run func()) string {
	originalStdout := os.Stdout
	readEnd, writeEnd, _ := os.Pipe()
	os.Stdout = writeEnd
	outputChannel := make(chan string)
	go func() {
		content, _ := io.ReadAll(readEnd)
		outputChannel <- string(content)
	}()
	run()
	writeEnd.Close()
	os.Stdout = originalStdout
	return <-outputChannel
}

func foundLines(output string) []string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if index := strings.Index(line, "[FOUND] "); index >= 0 {
			lines = append(lines, line[index+len("[FOUND] "):])
		}
	}
	sort.Strings(lines)
	return lines
}

func scanWithWorkers(filePath string, workerCount int, keywords []string) []string {
	information, _ := os.Stat(filePath)
	fileSize := information.Size()
	chunkSize := fileSize / int64(workerCount)
	output := captureOutput(func() {
		for workerIndex := 0; workerIndex < workerCount; workerIndex++ {
			start := int64(workerIndex) * chunkSize
			size := chunkSize
			if workerIndex == workerCount-1 {
				size = fileSize - start
			}
			processChunk(filePath, start, size, keywords, nil, workerIndex)
		}
	})
	return foundLines(output)
}

func TestParallelMatchesSequential(t *testing.T) {
	randomSource := rand.New(rand.NewSource(1))
	directory := t.TempDir()
	duplicateCases, missingCases, totalCases := 0, 0, 0
	for caseNumber := 0; caseNumber < 3000; caseNumber++ {
		lineCount := 1 + randomSource.Intn(12)
		var builder strings.Builder
		var expected []string
		for lineNumber := 0; lineNumber < lineCount; lineNumber++ {
			word := "INFO"
			if randomSource.Intn(2) == 0 {
				word = "ERROR"
			}
			line := fmt.Sprintf("%d %s %s", lineNumber, word, strings.Repeat("x", randomSource.Intn(20)))
			builder.WriteString(line + "\n")
			if strings.Contains(line, "ERROR") {
				expected = append(expected, line)
			}
		}
		sort.Strings(expected)
		filePath := filepath.Join(directory, "sample.log")
		os.WriteFile(filePath, []byte(builder.String()), 0o644)
		workerCount := 1 + randomSource.Intn(8)
		actual := scanWithWorkers(filePath, workerCount, []string{"ERROR"})
		totalCases++
		if len(actual) > len(expected) {
			duplicateCases++
		}
		if !containsAll(actual, expected) {
			missingCases++
		}
	}
	t.Logf("cases=%d duplicate=%d missing=%d", totalCases, duplicateCases, missingCases)
	if duplicateCases > 0 || missingCases > 0 {
		t.Fail()
	}
}

func containsAll(actual, expected []string) bool {
	counts := map[string]int{}
	for _, line := range actual {
		counts[line]++
	}
	for _, line := range expected {
		if counts[line] == 0 {
			return false
		}
		counts[line]--
	}
	return true
}

func TestEdgeCases(t *testing.T) {
	directory := t.TempDir()
	filePath := filepath.Join(directory, "sample.log")
	articleSample := "2026-11-16T00:00:01Z INFO api request started\n" +
		"2026-11-16T00:00:02Z WARN api request slow\n" +
		"2026-11-16T00:00:03Z ERROR api upstream timeout\n" +
		"2026-11-16T00:00:04Z INFO worker retry finished\n" +
		"2026-11-16T00:00:05Z ERROR worker write failed\n" +
		"2026-11-16T00:00:06Z INFO worker previous ERROR cleared\n"
	cases := []struct {
		name        string
		content     string
		workerCount int
	}{
		{"article sample, 4 workers", articleSample, 4},
		{"exact boundaries", "ERROR 001\nERROR 002\nERROR 003\nERROR 004\n", 4},
		{"no trailing newline", "INFO a\nERROR b\nERROR c", 3},
		{"crlf", "ERROR a\r\nINFO b\r\nERROR c\r\nERROR d\r\n", 3},
		{"file smaller than workers", "ERROR\n", 8},
		{"empty file", "", 4},
	}
	for _, testCase := range cases {
		os.WriteFile(filePath, []byte(testCase.content), 0o644)
		var expected []string
		for _, line := range strings.Split(testCase.content, "\n") {
			line = strings.TrimRight(line, "\r")
			if strings.Contains(line, "ERROR") {
				expected = append(expected, line)
			}
		}
		sort.Strings(expected)
		actual := scanWithWorkers(filePath, testCase.workerCount, []string{"ERROR"})
		if len(expected) == 0 && len(actual) == 0 {
			t.Logf("PASS %s", testCase.name)
			continue
		}
		if !reflect.DeepEqual(actual, expected) {
			t.Errorf("FAIL %s: expected %q got %q", testCase.name, expected, actual)
		} else {
			t.Logf("PASS %s", testCase.name)
		}
	}
}

func TestRandomWithCrlfAndNoTrailingNewline(t *testing.T) {
	randomSource := rand.New(rand.NewSource(2))
	directory := t.TempDir()
	filePath := filepath.Join(directory, "sample.log")
	failures := 0
	for caseNumber := 0; caseNumber < 3000; caseNumber++ {
		lineEnding := "\n"
		if randomSource.Intn(2) == 0 {
			lineEnding = "\r\n"
		}
		lineCount := randomSource.Intn(10)
		var lines []string
		var expected []string
		for lineNumber := 0; lineNumber < lineCount; lineNumber++ {
			word := "INFO"
			if randomSource.Intn(2) == 0 {
				word = "ERROR"
			}
			line := fmt.Sprintf("%d %s %s", lineNumber, word, strings.Repeat("y", randomSource.Intn(15)))
			lines = append(lines, line)
			if strings.Contains(line, "ERROR") {
				expected = append(expected, line)
			}
		}
		content := strings.Join(lines, lineEnding)
		if lineCount > 0 && randomSource.Intn(2) == 0 {
			content += lineEnding
		}
		os.WriteFile(filePath, []byte(content), 0o644)
		sort.Strings(expected)
		actual := scanWithWorkers(filePath, 1+randomSource.Intn(12), []string{"ERROR"})
		if len(expected) == 0 && len(actual) == 0 {
			continue
		}
		if !reflect.DeepEqual(actual, expected) {
			failures++
		}
	}
	t.Logf("random crlf/no-newline failures=%d of 3000", failures)
	if failures > 0 {
		t.Fail()
	}
}
