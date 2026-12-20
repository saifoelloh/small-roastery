// Command traceability fails when an [MVP] requirement ID in the PRD has no test tagged with it.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

var (
	reqLine = regexp.MustCompile(`(?m)^- ([A-Z]+-\d+) \[MVP\]`)
	tagRef  = regexp.MustCompile(`\[([A-Z]+-\d+)\]`)
)

func isTestFile(path string) bool {
	return strings.HasSuffix(path, "_test.go") ||
		strings.HasSuffix(path, ".test.ts") || strings.HasSuffix(path, ".test.tsx") ||
		strings.Contains(filepath.ToSlash(path), "/e2e/") && strings.HasSuffix(path, ".ts")
}

// missing returns MVP requirement IDs from the PRD text that appear in no test file under roots.
// A non-empty prefixes list restricts the check to IDs whose prefix (the part before "-") is listed.
func missing(prd string, roots, prefixes []string) ([]string, error) {
	tagged := map[string]bool{}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".next") {
				return filepath.SkipDir
			}
			if d.IsDir() || !isTestFile(path) {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range tagRef.FindAllStringSubmatch(string(data), -1) {
				tagged[m[1]] = true
			}
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}

	var out []string
	for _, m := range reqLine.FindAllStringSubmatch(prd, -1) {
		if len(prefixes) > 0 && !slices.Contains(prefixes, strings.SplitN(m[1], "-", 2)[0]) {
			continue
		}
		if !tagged[m[1]] {
			out = append(out, m[1])
		}
	}
	sort.Strings(out)
	return out, nil
}

func main() {
	prdPath := flag.String("prd", "../docs/prd.md", "path to the PRD")
	roots := flag.String("roots", ".,../frontend", "comma-separated directories to scan for tests")
	prefix := flag.String("prefix", "", "comma-separated ID prefixes to enforce (e.g. INV,PAY); empty means all")
	flag.Parse()

	var prefixes []string
	if *prefix != "" {
		prefixes = strings.Split(*prefix, ",")
	}

	prd, err := os.ReadFile(*prdPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	ids, err := missing(string(prd), strings.Split(*roots, ","), prefixes)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if len(ids) > 0 {
		fmt.Printf("%d [MVP] requirements without a tagged test:\n%s\n", len(ids), strings.Join(ids, " "))
		os.Exit(1)
	}
}
