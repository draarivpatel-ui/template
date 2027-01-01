package main

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing/fstest"

	"github.com/eknkc/amber"
	famber "github.com/gofiber/template/amber/v3"
)

var amberViews = map[string]string{
	"page":            "h1 #{Title}\n",
	"layout":          "html\n  body\n    #{embed()}\n",
	"random":          "h1 #{Value}\n",
	"struct":          "h1 #{Title}:#{Number}\n",
	"same/name":       "b one\n",
	"other/same/name": "b two\n",
}

func amberDirectRender(name, src string, binding any) (string, error) {
	tmpl, err := amber.CompileData([]byte(src), name, amber.DefaultOptions)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	err = tmpl.Execute(&buf, binding)
	return buf.String(), err
}

func renderAmber(engine *famber.Engine, name string, binding any, layout ...string) (string, error) {
	var buf bytes.Buffer
	err := engine.Render(&buf, name, binding, layout...)
	return buf.String(), err
}

func checkAmber(cases []any) {
	engine := famber.New(writeExtViews(".amber", amberViews), ".amber")
	binding := namedMap{"Title": "<Hello>", "Value": "é"}

	compareRender("amber", "simple-variable", func() (string, error) {
		return amberDirectRender("page", amberViews["page"], binding)
	}, func() (string, error) {
		return renderAmber(engine, "page", binding)
	})
	compareRender("amber", "struct-binding", func() (string, error) {
		return amberDirectRender("struct", amberViews["struct"], person{Title: "<T>", Number: 3})
	}, func() (string, error) {
		return renderAmber(engine, "struct", person{Title: "<T>", Number: 3})
	})
	compareRender("amber", "two-files-one-name", func() (string, error) { return "<b>two</b>\n", nil }, func() (string, error) {
		return renderAmber(engine, "other/same/name", nil)
	})

	mapfs := fstest.MapFS{"index.amber": &fstest.MapFile{Data: []byte("h1 #{Title}\n")}}
	fsEngine := famber.NewFileSystem(http.FS(mapfs), ".amber")
	fsOut, fsErr := renderAmber(fsEngine, "index", map[string]any{"Title": "E"})
	info("amber", "embedfs-httpfs", fmt.Sprintf("out=%q err=%v", fsOut, fsErr))

	reloadDir := writeExtViews(".amber", map[string]string{"page": "| one\n"})
	reloadEngine := famber.New(reloadDir, ".amber")
	reloadEngine.Reload(true)
	firstOut, _ := renderAmber(reloadEngine, "page", nil)
	overwriteView(reloadDir, "page", ".amber", "| two\n")
	secondOut, _ := renderAmber(reloadEngine, "page", nil)
	if strings.Contains(firstOut, "one") && strings.Contains(secondOut, "two") {
		pass("amber", "reload-on", "one then two")
	} else {
		diff("amber", "reload-on", fmt.Sprintf("first=%q second=%q", firstOut, secondOut))
	}

	brokenDir := writeExtViews(".amber", map[string]string{"broken": "h1 #{{{", "good": "| ok\n"})
	brokenEngine := famber.New(brokenDir, ".amber")
	brokenOut, brokenErr := renderAmber(brokenEngine, "broken", nil)
	goodOut, goodErr := renderAmber(brokenEngine, "good", nil)
	info("amber", "broken-template-error", fmt.Sprintf("brokenOut=%q brokenErr=%v goodOut=%q goodErr=%v", brokenOut, brokenErr, goodOut, goodErr))

	recoveryDir := writeExtViews(".amber", map[string]string{"page": "h1 #{{{"})
	recoveryEngine := famber.New(recoveryDir, ".amber")
	recoveryEngine.Reload(true)
	checkBrokenRecovery("amber", recoveryEngine, recoveryDir, "page", ".amber", "| fixed\n")

	concurrentRender("amber", "race-many-requests", 80, func(int) error {
		var buf bytes.Buffer
		return engine.Render(&buf, "page", binding, "layout")
	})

	randomCompare("amber", cases, func(v any) (string, error) {
		return renderAmber(engine, "random", map[string]any{"Value": v})
	}, func(v any) (string, error) {
		return amberDirectRender("random", amberViews["random"], map[string]any{"Value": v})
	})
}
