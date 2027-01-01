package main

import (
	"bytes"
	"fmt"
	htemplate "html/template"
	"net/http"
	"path/filepath"
	"strings"
	"testing/fstest"

	"github.com/Joker/jade"
	fpug "github.com/gofiber/template/pug/v3"
)

var pugViews = map[string]string{
	"page":            "include partials/header.pug\nh1 #{.Title}\ninclude partials/footer.pug\n",
	"partials/header": "h2 H#{.Title}\n",
	"partials/footer": "h2 F\n",
	"layout":          "html\n  body\n    | {{embed}}\n",
	"random":          "h1 #{.Value}\n",
	"struct":          "h1 #{.Title}:#{.Number}\n",
	"same/name":       "b one\n",
	"other/same/name": "b two\n",
}

func pugDirectRender(dir, name, src string, binding any) (string, error) {
	compiled, err := jade.Parse(filepath.Join(dir, name+".pug"), []byte(src))
	if err != nil {
		return "", err
	}
	tmpl, err := htemplate.New(name).Parse(compiled)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	err = tmpl.Execute(&buf, binding)
	return buf.String(), err
}

func renderPug(engine *fpug.Engine, name string, binding any, layout ...string) (string, error) {
	var buf bytes.Buffer
	err := engine.Render(&buf, name, binding, layout...)
	return buf.String(), err
}

func checkPug(cases []any) {
	dir := writeExtViews(".pug", pugViews)
	engine := fpug.New(dir, ".pug")
	binding := namedMap{"Title": "<Hello>", "Value": "é"}

	compareRender("pug", "partials-subfolder", func() (string, error) {
		return pugDirectRender(dir, "page", pugViews["page"], binding)
	}, func() (string, error) {
		return renderPug(engine, "page", binding)
	})
	compareRender("pug", "struct-binding", func() (string, error) {
		return pugDirectRender(dir, "struct", pugViews["struct"], person{Title: "<T>", Number: 3})
	}, func() (string, error) {
		return renderPug(engine, "struct", person{Title: "<T>", Number: 3})
	})
	compareRender("pug", "two-files-one-name", func() (string, error) { return "<b>two</b>", nil }, func() (string, error) {
		return renderPug(engine, "other/same/name", nil)
	})

	delimViews := map[string]string{"page": "<% .Value %>\n"}
	delimDir := writeExtViews(".pug", delimViews)
	delimEngine := fpug.New(delimDir, ".pug")
	delimEngine.Delims("<%", "%>")
	compareRender("pug", "custom-delimiters-direct-action", func() (string, error) {
		compiled, err := jade.Parse(filepath.Join(delimDir, "page.pug"), []byte(delimViews["page"]))
		if err != nil {
			return "", err
		}
		tmpl := htemplate.New("page")
		tmpl.Delims("<%", "%>")
		if _, err := tmpl.Parse(compiled); err != nil {
			return "", err
		}
		var buf bytes.Buffer
		err = tmpl.Execute(&buf, map[string]any{"Value": "D"})
		return buf.String(), err
	}, func() (string, error) {
		return renderPug(delimEngine, "page", map[string]any{"Value": "D"})
	})

	mapfs := fstest.MapFS{"index.pug": &fstest.MapFile{Data: []byte("h1 #{.Title}\n")}}
	fsEngine := fpug.NewFileSystem(http.FS(mapfs), ".pug")
	fsOut, fsErr := renderPug(fsEngine, "index", map[string]any{"Title": "E"})
	info("pug", "embedfs-httpfs", fmt.Sprintf("out=%q err=%v", fsOut, fsErr))

	reloadDir := writeExtViews(".pug", map[string]string{"page": "| one\n"})
	reloadEngine := fpug.New(reloadDir, ".pug")
	reloadEngine.Reload(true)
	firstOut, _ := renderPug(reloadEngine, "page", nil)
	overwriteView(reloadDir, "page", ".pug", "| two\n")
	secondOut, _ := renderPug(reloadEngine, "page", nil)
	if strings.Contains(firstOut, "one") && strings.Contains(secondOut, "two") {
		pass("pug", "reload-on", "one then two")
	} else {
		diff("pug", "reload-on", fmt.Sprintf("first=%q second=%q", firstOut, secondOut))
	}

	brokenDir := writeExtViews(".pug", map[string]string{"broken": "h1 #{{{", "good": "| ok\n"})
	brokenEngine := fpug.New(brokenDir, ".pug")
	brokenOut, brokenErr := renderPug(brokenEngine, "broken", nil)
	goodOut, goodErr := renderPug(brokenEngine, "good", nil)
	info("pug", "broken-template-error", fmt.Sprintf("brokenOut=%q brokenErr=%v goodOut=%q goodErr=%v", brokenOut, brokenErr, goodOut, goodErr))

	recoveryDir := writeExtViews(".pug", map[string]string{"page": "h1 #{{{"})
	recoveryEngine := fpug.New(recoveryDir, ".pug")
	recoveryEngine.Reload(true)
	checkBrokenRecovery("pug", recoveryEngine, recoveryDir, "page", ".pug", "| fixed\n")

	concurrentRender("pug", "race-many-requests", 80, func(int) error {
		var buf bytes.Buffer
		return engine.Render(&buf, "page", binding, "layout")
	})

	randomCompare("pug", cases, func(v any) (string, error) {
		return renderPug(engine, "random", map[string]any{"Value": v})
	}, func(v any) (string, error) {
		return pugDirectRender(dir, "random", pugViews["random"], map[string]any{"Value": v})
	})
}
