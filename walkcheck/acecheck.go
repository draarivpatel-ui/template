package main

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing/fstest"

	face "github.com/gofiber/template/ace/v3"
	"github.com/yosssi/ace"
)

var aceViews = map[string]string{
	"page":            "h1 {{.Title}}\n",
	"layout":          "html\n  body\n    {{embed}}\n",
	"random":          "h1 {{.Value}}\n",
	"struct":          "h1 {{.Title}}:{{.Number}}\n",
	"same/name":       "b one\n",
	"other/same/name": "b two\n",
}

func aceDirectRender(name, src string, binding any) (string, error) {
	opts := &ace.Options{Extension: "ace"}
	source := ace.NewSource(ace.NewFile(name, []byte(src)), ace.NewFile("", nil), nil)
	result, err := ace.ParseSource(source, opts)
	if err != nil {
		return "", err
	}
	tmpl, err := ace.CompileResult(name, result, opts)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	err = tmpl.Execute(&buf, binding)
	return buf.String(), err
}

func renderAce(engine *face.Engine, name string, binding any, layout ...string) (string, error) {
	var buf bytes.Buffer
	err := engine.Render(&buf, name, binding, layout...)
	return buf.String(), err
}

func checkAce(cases []any) {
	engine := face.New(writeExtViews(".ace", aceViews), ".ace")
	binding := namedMap{"Title": "<Hello>", "Value": "é"}

	compareRender("ace", "simple-variable", func() (string, error) {
		return aceDirectRender("page", aceViews["page"], binding)
	}, func() (string, error) {
		return renderAce(engine, "page", binding)
	})
	compareRender("ace", "struct-binding", func() (string, error) {
		return aceDirectRender("struct", aceViews["struct"], person{Title: "<T>", Number: 3})
	}, func() (string, error) {
		return renderAce(engine, "struct", person{Title: "<T>", Number: 3})
	})
	compareRender("ace", "two-files-one-name", func() (string, error) { return "<b>two</b>", nil }, func() (string, error) {
		return renderAce(engine, "other/same/name", nil)
	})

	mapfs := fstest.MapFS{"index.ace": &fstest.MapFile{Data: []byte("h1 {{.Title}}\n")}}
	fsEngine := face.NewFileSystem(http.FS(mapfs), ".ace")
	fsOut, fsErr := renderAce(fsEngine, "index", map[string]any{"Title": "E"})
	info("ace", "embedfs-httpfs", fmt.Sprintf("out=%q err=%v", fsOut, fsErr))

	reloadDir := writeExtViews(".ace", map[string]string{"page": "| one\n"})
	reloadEngine := face.New(reloadDir, ".ace")
	reloadEngine.Reload(true)
	firstOut, _ := renderAce(reloadEngine, "page", nil)
	overwriteView(reloadDir, "page", ".ace", "| two\n")
	secondOut, _ := renderAce(reloadEngine, "page", nil)
	if strings.Contains(firstOut, "one") && strings.Contains(secondOut, "two") {
		pass("ace", "reload-on", "one then two")
	} else {
		diff("ace", "reload-on", fmt.Sprintf("first=%q second=%q", firstOut, secondOut))
	}

	brokenDir := writeExtViews(".ace", map[string]string{"broken": "= nope", "good": "| ok\n"})
	brokenEngine := face.New(brokenDir, ".ace")
	brokenOut, brokenErr := renderAce(brokenEngine, "broken", nil)
	goodOut, goodErr := renderAce(brokenEngine, "good", nil)
	info("ace", "broken-template-error", fmt.Sprintf("brokenOut=%q brokenErr=%v goodOut=%q goodErr=%v", brokenOut, brokenErr, goodOut, goodErr))

	recoveryDir := writeExtViews(".ace", map[string]string{"page": "= nope"})
	recoveryEngine := face.New(recoveryDir, ".ace")
	recoveryEngine.Reload(true)
	checkBrokenRecovery("ace", recoveryEngine, recoveryDir, "page", ".ace", "| fixed\n")

	concurrentRender("ace", "race-many-requests", 80, func(int) error {
		var buf bytes.Buffer
		return engine.Render(&buf, "page", binding, "layout")
	})

	randomCompare("ace", cases, func(v any) (string, error) {
		return renderAce(engine, "random", map[string]any{"Value": v})
	}, func(v any) (string, error) {
		return aceDirectRender("random", aceViews["random"], map[string]any{"Value": v})
	})
}
