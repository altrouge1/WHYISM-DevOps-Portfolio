/*
Abnormal.go
   A Go program to scan large log files for abnormal patterns based on user-defined keywords and regex patterns.
   It processes the log file in parallel using goroutines for efficiency.
   The program reads a configuration file (config.json) to get the target log file path,
   keywords to search for, and an optional regex pattern to extract additional information from matched log lines.
*/

package main

/*
	bufio: Provides buffered I/O operations for efficient reading of files.
	fmt: For formatted I/O operations like printing to console.
	os: Provides functions to interact with the operating system, such as file handling.
	regexp: For compiling and using regular expressions.
	runtime: To get information about the Go runtime, such as number of CPU cores.
	strings: For string manipulation functions.
	sync: Provides synchronization primitives like WaitGroup for managing goroutines.
*/
import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

// Main function to execute the log scanner program
func runAbnormalMode(config *Config) {
	file, err := os.Open(config.TargetLogPath)
	// Handle file open error
	if err != nil {
		fmt.Printf("[ERROR] Failed to open file: %v\n", err)
		return
	}
	defer file.Close()
	// Get file size for chunking the log file among workers
	stat, err := file.Stat()
	if err != nil {
		fmt.Printf("[ERROR] Failed to get file info: %v\n", err)
		return
	}
	// Calculate number of workers and chunk size based on file size and CPU cores available
	fileSize := stat.Size()
	numWorkers := runtime.NumCPU()
	chunkSize := fileSize / int64(numWorkers)
	var WaitGroup sync.WaitGroup

	fmt.Printf("[SYSTEM] Parallel Scan: %d Workers / %d GB\n", numWorkers, fileSize/1024/1024/1024)

	var regex *regexp.Regexp
	// Handle regex compilation error
	if config.LogPattern != "" {
		regex = regexp.MustCompile(config.LogPattern)
	}
	// Launch goroutines for each worker to process chunks of the log file in parallel
	for Workers := 0; Workers < numWorkers; Workers++ {
		start := int64(Workers) * chunkSize
		size := chunkSize
		if Workers == numWorkers-1 {
			size = fileSize - start
		}
		// Increment WaitGroup counter and launch goroutine for processing the chunk
		WaitGroup.Add(1)
		go func(id int, start, size int64) {
			defer WaitGroup.Done()
			processChunk(config.TargetLogPath, start, size, config.Keywords, regex, id)
		}(Workers, start, size)
	}

	WaitGroup.Wait()
	fmt.Println("[SYSTEM] Parallel Scan Complete.")
}

// Function to process a chunk of the log file by a worker goroutine.
// A worker owns every line whose first byte is in [start, start+size).
// Lines that start before the chunk belong to the previous worker, and
// lines that start at or after the chunk end belong to the next worker.
func processChunk(filePath string, start, size int64, keywords []string, regex *regexp.Regexp, workerID int) {
	file, err := os.Open(filePath)
	if err != nil {
		fmt.Printf("[Worker %d] [ERROR] Failed to open file: %v\n", workerID, err)
		return
	}
	defer file.Close()

	chunkEnd := start + size
	position := start
	// Start one byte early so that a line beginning exactly at start is kept.
	// Reading up to the first newline from there skips only the line that
	// began before this chunk.
	seekPosition := start
	if start > 0 {
		seekPosition = start - 1
	}
	if _, err := file.Seek(seekPosition, io.SeekStart); err != nil {
		fmt.Printf("[Worker %d] [ERROR] Failed to seek file: %v\n", workerID, err)
		return
	}

	reader := bufio.NewReader(file)
	if start > 0 {
		skippedBytes, err := reader.ReadBytes('\n')
		if err != nil && err != io.EOF {
			fmt.Printf("[Worker %d] [ERROR] Failed to read line: %v\n", workerID, err)
			return
		}
		// position is now the offset of the first line that starts at or after start.
		position = seekPosition + int64(len(skippedBytes))
	}

	// Read whole lines while the next line starts inside this chunk.
	for position < chunkEnd {
		rawLine, err := reader.ReadBytes('\n')
		if len(rawLine) == 0 {
			if err != nil && err != io.EOF {
				fmt.Printf("[Worker %d] [ERROR] Failed to read line: %v\n", workerID, err)
			}
			return
		}
		position += int64(len(rawLine))
		line := strings.TrimRight(string(rawLine), "\r\n")

		// Check for presence of any keyword in the current line
		found := false
		for _, keyword := range keywords {
			if strings.Contains(line, keyword) {
				found = true
				break
			}
		}
		// If a keyword is found, check for regex pattern and output results accordingly
		if found {
			if regex != nil {
				matches := regex.FindStringSubmatch(line)
				if len(matches) > 1 {
					fmt.Printf("[Worker %d] [DETECTED] %v\n", workerID, matches[1:])
				} else {
					fmt.Printf("[Worker %d] [RAW] %s\n", workerID, line)
				}
			} else {
				fmt.Printf("[Worker %d] [FOUND] %s\n", workerID, line)
			}
		}
		if err != nil {
			// io.EOF after the last line without a trailing newline
			return
		}
	}
}
