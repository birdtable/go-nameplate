// Command removed names each line of the promise index at the last tag that the head's index lacks and the declared file does
// not list (api/contract.txt). It is run by `task contract` with three files: the index at the base tag, the
// index at the head, and api/breaks/<base tag>.contract.txt (empty when there is none).
//
// Built on: the standard library.
// Adds: the line by line comparison of the two indexes, and the exit code.
// Configured by: its four arguments.
package main

import (
	"io"
	"log"
	"os"
	"slices"
	"strings"
)

// lost is each line of old that cur lacks and declared does not list.
func lost(old, cur, declared string) []string {
	var out []string
	kept := strings.Split(cur, "\n")
	listed := strings.Split(declared, "\n")
	for l := range strings.SplitSeq(old, "\n") {
		if l == "" || slices.Contains(kept, l) || slices.Contains(listed, l) {
			continue
		}
		out = append(out, l)
	}
	return out
}

func main() {
	os.Exit(run(os.Args[1:], os.Stderr)) //nolint:forbidigo // cli.errors.3: main hands run the process's stream
}

// run ends with 0 when no line is lost, 1 when one is or a file cannot be read, and 2 for a wrong call.
func run(args []string, stderr io.Writer) int {
	say := log.New(stderr, "", 0)
	if len(args) != 4 {
		say.Println("usage: removed <base tag> <old> <current> <declared>")
		return 2
	}
	var text [3]string
	for i := range text {
		b, err := os.ReadFile(args[i+1]) //nolint:gosec // G703: the files are the ones the contract task names
		if err != nil {
			say.Println("contract:", err)
			return 1
		}
		text[i] = string(b)
	}
	bad := lost(text[0], text[1], text[2])
	for _, l := range bad {
		say.Printf("contract: api/contract.txt lost a line since %s, and api/breaks/%s.contract.txt does not list it: %s", args[0], args[0], l)
	}
	if len(bad) > 0 {
		return 1
	}
	return 0
}
