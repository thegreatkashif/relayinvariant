package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/thegreatkashif/relayinvariant"
)

type paths []string

func (p *paths) String() string     { return strings.Join(*p, ",") }
func (p *paths) Set(s string) error { *p = append(*p, s); return nil }

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("relayinvariant", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var protect paths
	fs.Var(&protect, "protect", "JSON Pointer to protect (repeatable); default: whole document")
	contract := fs.String("contract", "", "JSON field mapping contract (one pointer per stage)")
	asJSON := fs.Bool("json", false, "machine-readable report")
	redact := fs.Bool("redact-paths", false, "hide property names and indexes")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: relayinvariant [--json] [--protect /field | --contract contract.json] [--redact-paths] stage0.json stage1.json [stage2.json ...]")
		fmt.Fprintln(stderr, "       relayinvariant --version")
		fs.PrintDefaults()
	}
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		if _, err := fmt.Fprintln(stdout, "relayinvariant 0.1.0"); err != nil {
			fmt.Fprintln(stderr, "unable to write output")
			return 2
		}
		return 0
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	files := fs.Args()
	if len(files) < 2 || len(files) > 32 {
		fs.Usage()
		return 2
	}
	// Reject invalid invocation before opening snapshots or blocking on stdin.
	if len(protect) > 0 && *contract != "" {
		fmt.Fprintln(stderr, "protect and contract are mutually exclusive")
		return 2
	}
	if len(protect) > relayinvariant.MaxProtectedFields {
		fmt.Fprintln(stderr, "too many protected fields")
		return 2
	}
	stdinCount := 0
	for _, path := range files {
		if path == "-" {
			stdinCount++
		}
	}
	if stdinCount > 1 {
		fmt.Fprintln(stderr, "stdin may be used only once")
		return 2
	}
	values := make([]relayinvariant.Snapshot, 0, len(files))
	total := 0
	for i, path := range files {
		var reader io.Reader
		var file *os.File
		if path == "-" {
			reader = stdin
		} else {
			var err error
			info, err := os.Stat(path)
			if err != nil || !info.Mode().IsRegular() {
				fmt.Fprintf(stderr, "stage %d: expected a regular readable file\n", i)
				return 2
			}
			file, err = os.Open(path)
			if err != nil {
				fmt.Fprintf(stderr, "stage %d: unable to open snapshot\n", i)
				return 2
			}
			info, err = file.Stat()
			if err != nil || !info.Mode().IsRegular() {
				file.Close()
				fmt.Fprintf(stderr, "stage %d: expected a regular file\n", i)
				return 2
			}
			reader = file
		}
		data, err := io.ReadAll(io.LimitReader(reader, relayinvariant.MaxBytes+1))
		if file != nil {
			file.Close()
		}
		if err != nil {
			fmt.Fprintf(stderr, "stage %d: unable to read snapshot\n", i)
			return 2
		}
		total += len(data)
		if total > 64<<20 {
			fmt.Fprintln(stderr, "combined snapshot size exceeds 64 MiB")
			return 2
		}
		v, err := relayinvariant.Parse(data)
		if err != nil {
			fmt.Fprintf(stderr, "stage %d: %s\n", i, err)
			return 2
		}
		values = append(values, v)
	}
	var mappings [][]string
	if *contract != "" {
		info, err := os.Stat(*contract)
		if err != nil || !info.Mode().IsRegular() {
			fmt.Fprintln(stderr, "contract: expected a regular file")
			return 2
		}
		file, err := os.Open(*contract)
		if err != nil {
			fmt.Fprintln(stderr, "unable to open contract")
			return 2
		}
		data, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
		file.Close()
		if err != nil {
			fmt.Fprintln(stderr, "unable to read contract")
			return 2
		}
		mappings, err = relayinvariant.ParseContract(data)
		if err != nil {
			fmt.Fprintln(stderr, "contract:", err)
			return 2
		}
	}
	result, err := relayinvariant.Compare(values, relayinvariant.Options{Protect: protect, Mappings: mappings, RedactPaths: *redact})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if enc.Encode(result) != nil {
			fmt.Fprintln(stderr, "unable to write output")
			return 2
		}
	} else {
		reportOutput := bufio.NewWriter(stdout)
		for _, t := range result.Transitions {
			fmt.Fprintf(reportOutput, "Stage %d -> %d: %d change(s)\n", t.From, t.To, len(t.Findings))
			for _, f := range t.Findings {
				if f.Field > 0 {
					fmt.Fprintf(reportOutput, "  field %d:", f.Field)
				}
				if f.Path == nil {
					fmt.Fprintf(reportOutput, "  %s (path omitted)\n", f.Code)
				} else {
					fmt.Fprintf(reportOutput, "  %s at %q\n", f.Code, *f.Path)
				}
			}
			if t.Truncated {
				fmt.Fprintln(reportOutput, "  Additional changes omitted")
			}
		}
		if result.FirstChangedStage == nil {
			fmt.Fprintln(reportOutput, "No changes in selected data.")
		} else {
			fmt.Fprintf(reportOutput, "First changed stage: %d; final matches initial: %t\n", *result.FirstChangedStage, result.EndMatchesStart)
		}
		if err := reportOutput.Flush(); err != nil {
			fmt.Fprintln(stderr, "unable to write output")
			return 2
		}
	}
	if result.FirstChangedStage != nil {
		return 1
	}
	return 0
}
func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
