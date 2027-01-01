package main

import (
	"bytes"
	"fmt"
	"net/http"
	"testing/fstest"

	cmustache "github.com/cbroglie/mustache"
	fmustache "github.com/gofiber/template/mustache/v3"
)

var mustacheViews = map[string]string{
	"page":            `{{> partials/header }}<h1>{{Title}}</h1>{{> partials/footer }}`,
	"rooted":          `{{> /partials/header }}`,
	"qualified":       `{{> views/partials/header }}`,
	"partials/header": `<h2>H{{Title}}</h2>`,
	"partials/footer": `<h2>F</h2>`,
	"layout":          `<html><body>{{{embed}}}</body></html>`,
	"contentlayout":   `<html><body>{{{content}}}</body></html>`,
	"struct":          `{{Title}}:{{Number}}`,
	"random":          `{{Value}}`,
	"delimchange":     `{{=<% %>=}}<% Value %>`,
	"same/name":       `<b>one</b>`,
	"other/same/name": `<b>two</b>`,
}

func mustachePartials(files map[string]string) *cmustache.StaticProvider {
	partials := map[string]string{}
	for name, src := range files {
		partials[name] = src
		partials["/"+name] = src
		partials["views/"+name] = src
	}
	return &cmustache.StaticProvider{Partials: partials}
}

func mustacheDirectTemplate(name string, files map[string]string) (*cmustache.Template, error) {
	return cmustache.ParseStringPartials(files[name], mustachePartials(files))
}

func mustacheDirectRender(name string, files map[string]string, binding any) (string, error) {
	tmpl, err := mustacheDirectTemplate(name, files)
	if err != nil {
		return "", err
	}
	return tmpl.Render(binding)
}

func renderMustache(engine *fmustache.Engine, name string, binding any, layout ...string) (string, error) {
	var buf bytes.Buffer
	err := engine.Render(&buf, name, binding, layout...)
	return buf.String(), err
}

func checkMustache(cases []any) {
	engine := fmustache.New(writeNamedViewsDir(".mustache", mustacheViews), ".mustache")
	binding := namedMap{"Title": "<Hello>", "Value": "é"}

	compareRender("mustache", "partial-subfolder", func() (string, error) {
		return mustacheDirectRender("page", mustacheViews, binding)
	}, func() (string, error) {
		return renderMustache(engine, "page", binding)
	})
	compareRender("mustache", "root-anchored-partial", func() (string, error) {
		return mustacheDirectRender("rooted", mustacheViews, binding)
	}, func() (string, error) {
		return renderMustache(engine, "rooted", binding)
	})
	compareRender("mustache", "directory-qualified-partial", func() (string, error) {
		return mustacheDirectRender("qualified", mustacheViews, binding)
	}, func() (string, error) {
		return renderMustache(engine, "qualified", binding)
	})
	compareRender("mustache", "two-files-one-name", func() (string, error) { return "<b>two</b>", nil }, func() (string, error) {
		return renderMustache(engine, "other/same/name", nil)
	})
	compareRender("mustache", "struct-binding", func() (string, error) {
		return mustacheDirectRender("struct", mustacheViews, person{Title: "<T>", Number: 3})
	}, func() (string, error) {
		return renderMustache(engine, "struct", person{Title: "<T>", Number: 3})
	})
	compareRender("mustache", "delimiter-change-tag", func() (string, error) {
		return mustacheDirectRender("delimchange", mustacheViews, map[string]any{"Value": "D"})
	}, func() (string, error) {
		return renderMustache(engine, "delimchange", map[string]any{"Value": "D"})
	})

	page, err := mustacheDirectRender("page", mustacheViews, binding)
	if err != nil {
		diff("mustache", "layout", "direct page: "+err.Error())
	} else {
		compareRender("mustache", "layout", func() (string, error) { return "<html><body>" + page + "</body></html>", nil }, func() (string, error) {
			return renderMustache(engine, "page", binding, "layout")
		})
		pageTemplate, _ := mustacheDirectTemplate("page", mustacheViews)
		layoutTemplate, _ := mustacheDirectTemplate("contentlayout", mustacheViews)
		compareRender("mustache", "direct-content-layout-shape", func() (string, error) {
			return pageTemplate.RenderInLayout(layoutTemplate, binding)
		}, func() (string, error) {
			contentEngine := fmustache.New(writeNamedViewsDir(".mustache", mustacheViews), ".mustache")
			contentEngine.Layout("content")
			return renderMustache(contentEngine, "page", binding, "contentlayout")
		})
	}

	delimEngine := fmustache.New(writeExtViews(".mustache", map[string]string{"page": `<% Value %>`}), ".mustache")
	delimEngine.Delims("<%", "%>")
	delimOut, delimErr := renderMustache(delimEngine, "page", map[string]any{"Value": "D"})
	info("mustache", "custom-delimiters-probe", fmt.Sprintf("out=%q err=%v", delimOut, delimErr))

	mapfs := fstest.MapFS{"index.mustache": &fstest.MapFile{Data: []byte(`<h1>{{Title}}</h1>`)}}
	fsEngine := fmustache.NewFileSystem(http.FS(mapfs), ".mustache")
	compareRender("mustache", "embedfs-httpfs", func() (string, error) { return "<h1>E</h1>", nil }, func() (string, error) {
		return renderMustache(fsEngine, "index", map[string]any{"Title": "E"})
	})

	reloadDir := writeExtViews(".mustache", map[string]string{"page": `one`})
	reloadEngine := fmustache.New(reloadDir, ".mustache")
	reloadEngine.Reload(true)
	firstOut, _ := renderMustache(reloadEngine, "page", nil)
	overwriteView(reloadDir, "page", ".mustache", `two`)
	secondOut, _ := renderMustache(reloadEngine, "page", nil)
	if firstOut == "one" && secondOut == "two" {
		pass("mustache", "reload-on", "one then two")
	} else {
		diff("mustache", "reload-on", fmt.Sprintf("first=%q second=%q", firstOut, secondOut))
	}

	brokenDir := writeExtViews(".mustache", map[string]string{"broken": `{{> missing }}`, "good": `ok`})
	brokenEngine := fmustache.New(brokenDir, ".mustache")
	brokenOut, brokenErr := renderMustache(brokenEngine, "broken", nil)
	goodOut, goodErr := renderMustache(brokenEngine, "good", nil)
	info("mustache", "missing-partial-load-error", fmt.Sprintf("brokenOut=%q brokenErr=%v goodOut=%q goodErr=%v", brokenOut, brokenErr, goodOut, goodErr))

	recoveryDir := writeExtViews(".mustache", map[string]string{"page": `{{> missing }}`})
	recoveryEngine := fmustache.New(recoveryDir, ".mustache")
	recoveryEngine.Reload(true)
	checkBrokenRecovery("mustache", recoveryEngine, recoveryDir, "page", ".mustache", `fixed`)

	concurrentRender("mustache", "race-many-requests", 80, func(int) error {
		var buf bytes.Buffer
		return engine.Render(&buf, "page", binding, "layout")
	})

	randomTemplate, randomErr := mustacheDirectTemplate("random", mustacheViews)
	if randomErr != nil {
		diff("mustache", "random-bindings", "direct parse: "+randomErr.Error())
		return
	}
	randomCompare("mustache", cases, func(v any) (string, error) {
		return renderMustache(engine, "random", map[string]any{"Value": v})
	}, func(v any) (string, error) {
		return randomTemplate.Render(map[string]any{"Value": v})
	})
}
