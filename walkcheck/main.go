package main

import (
	"fmt"
	"math/rand"
	"os"
	"strings"
	"time"
)

type person struct {
	Title  string
	Name   string
	Number int
}

type namedMap map[string]any

var counts = map[string]int{}

func clean(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\n", "\\n"), "\r", "\\r")
}

func record(engine, name, status, detail string) {
	counts[status]++
	fmt.Printf("WALK|%s|%s|%s|%s\n", engine, name, status, clean(detail))
}

func pass(engine, name, detail string) { record(engine, name, "PASS", detail) }
func diff(engine, name, detail string) { record(engine, name, "DIFF", detail) }
func info(engine, name, detail string) { record(engine, name, "INFO", detail) }

func compareOut(engine, name, want, got string, wantErr, gotErr error) {
	if wantErr != nil || gotErr != nil {
		if (wantErr != nil) == (gotErr != nil) {
			pass(engine, name, fmt.Sprintf("both error; direct=%v wrapper=%v", wantErr, gotErr))
		} else {
			diff(engine, name, fmt.Sprintf("error mismatch direct=%v wrapper=%v got=%q", wantErr, gotErr, got))
		}
		return
	}
	if want != got {
		diff(engine, name, fmt.Sprintf("direct=%q wrapper=%q", want, got))
		return
	}
	pass(engine, name, fmt.Sprintf("out=%q", got))
}

func safely(fn func() (string, error)) (out string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return fn()
}

func writeExtViews(ext string, files map[string]string) string {
	dir, err := os.MkdirTemp("", "gtpl-walk-views-")
	if err != nil {
		panic(err)
	}
	for name, body := range files {
		path := dir + string(os.PathSeparator) + name + ext
		if slash := strings.LastIndex(path, "/"); slash >= 0 {
			if err := os.MkdirAll(path[:slash], 0o700); err != nil {
				panic(err)
			}
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			panic(err)
		}
	}
	return dir
}

func writeNamedViewsDir(ext string, files map[string]string) string {
	root, err := os.MkdirTemp("", "gtpl-walk-root-")
	if err != nil {
		panic(err)
	}
	dir := root + string(os.PathSeparator) + "views"
	if err := os.MkdirAll(dir, 0o700); err != nil {
		panic(err)
	}
	for name, body := range files {
		path := dir + string(os.PathSeparator) + name + ext
		if slash := strings.LastIndex(path, "/"); slash >= 0 {
			if err := os.MkdirAll(path[:slash], 0o700); err != nil {
				panic(err)
			}
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			panic(err)
		}
	}
	return dir
}

func overwriteView(dir, name, ext, body string) {
	path := dir + string(os.PathSeparator) + name + ext
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		panic(err)
	}
}

func randomValues(n int) []any {
	fixed := []any{
		"", "plain", "<tag>&\"'", "é中🙂", "e\u0301", strings.Repeat("long", 300), "line\nbreak",
		0, 1, -1, int64(-9223372036854775808), uint64(18446744073709551615), 3.25, -0.0, true, false, nil,
		time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, time.January, 1, 0, 0, 0, 0, time.FixedZone("UTC+14", 14*3600)),
		[]string{"<x>", "é"}, map[string]any{"a": "<x>"}, person{Title: "<T>", Name: "é", Number: -7},
	}
	out := make([]any, 0, n)
	out = append(out, fixed...)
	r := rand.New(rand.NewSource(1225))
	alphabet := []rune("abzé中🙂<>&\"' \n\t")
	for len(out) < n {
		switch r.Intn(8) {
		case 0:
			out = append(out, r.Int63()-int64(1<<62))
		case 1:
			out = append(out, r.Float64()*2000-1000)
		case 2:
			out = append(out, r.Intn(2) == 0)
		case 3:
			out = append(out, nil)
		case 4:
			out = append(out, []any{r.Intn(100), "<x>", "é"})
		case 5:
			out = append(out, map[string]any{"k": r.Intn(100), "html": "<x>"})
		case 6:
			out = append(out, person{Title: fmt.Sprintf("t%d", r.Intn(1000)), Name: "é中", Number: r.Intn(2000) - 1000})
		default:
			nr := 1 + r.Intn(24)
			var b strings.Builder
			for range nr {
				b.WriteRune(alphabet[r.Intn(len(alphabet))])
			}
			out = append(out, b.String())
		}
	}
	return out
}

func randomCompare(engine string, cases []any, wrapped, direct func(any) (string, error)) {
	mismatches := 0
	first := ""
	for i, value := range cases {
		got, gotErr := safely(func() (string, error) { return wrapped(value) })
		want, wantErr := safely(func() (string, error) { return direct(value) })
		if (wantErr != nil) != (gotErr != nil) || (wantErr == nil && gotErr == nil && want != got) {
			mismatches++
			if first == "" {
				first = fmt.Sprintf("case=%d value=%#v direct=%q directErr=%v wrapper=%q wrapperErr=%v", i, value, want, wantErr, got, gotErr)
			}
		}
	}
	if mismatches == 0 {
		pass(engine, "random-bindings", fmt.Sprintf("%d cases matched", len(cases)))
	} else {
		diff(engine, "random-bindings", fmt.Sprintf("%d of %d mismatched; %s", mismatches, len(cases), first))
	}
}

func main() {
	randomCases := randomValues(700)

	checkHTML(randomCases)
	checkHandlebars(randomCases)
	checkMustache(randomCases)
	checkDjango(randomCases)
	checkJinja(randomCases)
	checkJet(randomCases)
	checkSlim(randomCases)
	checkPug(randomCases[:150])
	checkAmber(randomCases[:150])
	checkAce(randomCases[:150])
	checkREADMEExamples()
	checkCustomLayoutNames()

	fmt.Printf("WALK_SUMMARY|PASS=%d|DIFF=%d|INFO=%d\n", counts["PASS"], counts["DIFF"], counts["INFO"])
}
