package main

import (
	"bytes"
	"fmt"
	"html"
	"net/http"
	"strings"
	"testing/fstest"

	"github.com/flosch/pongo2/v6"
	fdjango "github.com/gofiber/template/django/v4"
)

var djangoViews = map[string]string{
	"page":            `{% include "partials/header.django" %}<h1>{{ Title }}</h1>{% include "partials/footer.django" %}`,
	"partials/header": `<h2>H{{ Title }}</h2>`,
	"partials/footer": `<h2>F</h2>`,
	"layout":          `<html><body>{{embed}}</body></html>`,
	"random":          `{{ Value }}`,
	"ancestor":        `<a>{% block body %}A{% endblock %}</a>`,
	"descendant":      `{% extends "ancestor.django" %}{% block body %}D{{ Title }}{% endblock %}`,
	"same/name":       `<b>one</b>`,
	"other/same/name": `<b>two</b>`,
	"escape":          `{{ Value }}`,
}

func djangoPongoContext(binding any) pongo2.Context {
	if ctx, ok := binding.(pongo2.Context); ok {
		return ctx
	}
	return pongo2.Context(mapEntries(binding))
}

func djangoDirectRender(dir, source string, binding any) (string, error) {
	loader, err := pongo2.NewLocalFileSystemLoader(dir)
	if err != nil {
		return "", err
	}
	set := pongo2.NewSet("walkdjango", loader)
	tmpl, err := set.FromBytes([]byte(source))
	if err != nil {
		return "", err
	}
	return tmpl.Execute(djangoPongoContext(binding))
}

func djangoDirectRenderWithGlobals(dir, source string, binding any, globals map[string]any) (string, error) {
	loader, err := pongo2.NewLocalFileSystemLoader(dir)
	if err != nil {
		return "", err
	}
	set := pongo2.NewSet("walkdjango-globals", loader)
	set.Globals.Update(globals)
	tmpl, err := set.FromBytes([]byte(source))
	if err != nil {
		return "", err
	}
	return tmpl.Execute(djangoPongoContext(binding))
}

func djangoDirectRenderFile(dir, name string, binding any) (string, error) {
	loader, err := pongo2.NewLocalFileSystemLoader(dir)
	if err != nil {
		return "", err
	}
	set := pongo2.NewSet("walkdjango-file", loader)
	tmpl, err := set.FromFile(name)
	if err != nil {
		return "", err
	}
	return tmpl.Execute(djangoPongoContext(binding))
}

func renderDjango(engine *fdjango.Engine, name string, binding any, layout ...string) (string, error) {
	var buf bytes.Buffer
	err := engine.Render(&buf, name, binding, layout...)
	return buf.String(), err
}

func checkDjango(cases []any) {
	pongo2.SetAutoescape(true)
	dir := writeExtViews(".django", djangoViews)
	engine := fdjango.New(dir, ".django")
	binding := namedMap{"Title": "<Hello>", "Value": "é"}

	compareRender("django", "include-subfolder", func() (string, error) {
		return djangoDirectRender(dir, djangoViews["page"], binding)
	}, func() (string, error) {
		return renderDjango(engine, "page", binding)
	})
	compareRender("django", "template-inheritance", func() (string, error) {
		return djangoDirectRender(dir, djangoViews["descendant"], binding)
	}, func() (string, error) {
		return renderDjango(engine, "descendant", binding)
	})
	relativeViews := map[string]string{
		"partials/header":     djangoViews["partials/header"],
		"sub/relativeinclude": `{% include "../partials/header.django" %}`,
	}
	relativeDir := writeExtViews(".django", relativeViews)
	relativeEngine := fdjango.New(relativeDir, ".django")
	compareRender("django", "relative-include", func() (string, error) {
		return djangoDirectRenderFile(relativeDir, "sub/relativeinclude.django", binding)
	}, func() (string, error) {
		return renderDjango(relativeEngine, "sub/relativeinclude", binding)
	})
	compareRender("django", "two-files-one-name", func() (string, error) { return "<b>two</b>", nil }, func() (string, error) {
		return renderDjango(engine, "other/same/name", nil)
	})

	page, err := djangoDirectRender(dir, djangoViews["page"], binding)
	if err != nil {
		diff("django", "layout", "direct page: "+err.Error())
	} else {
		compareRender("django", "layout", func() (string, error) { return "<html><body>" + page + "</body></html>", nil }, func() (string, error) {
			return renderDjango(engine, "page", binding, "layout")
		})
	}

	compareRender("django", "dotted-key-dropped-documented", func() (string, error) { return "", nil }, func() (string, error) {
		return renderDjango(engine, "random", map[string]any{"dot.key": "DOT"})
	})
	structOut, structErr := renderDjango(engine, "random", person{Title: "T"})
	info("django", "struct-binding-probe", fmt.Sprintf("out=%q err=%v (pongo2 contexts are maps)", structOut, structErr))

	// Autoescape off is a per-engine setting even though pongo2 stores it globally.
	autoDir := writeExtViews(".django", map[string]string{"page": `{{ Value }}`})
	autoEngine := fdjango.New(autoDir, ".django")
	autoEngine.SetAutoEscape(false)
	pongo2.SetAutoescape(false)
	wantRaw, wantRawErr := djangoDirectRender(autoDir, `{{ Value }}`, pongo2.Context{"Value": "<x>"})
	pongo2.SetAutoescape(true)
	compareRender("django", "autoescape-off", func() (string, error) { return wantRaw, wantRawErr }, func() (string, error) {
		return renderDjango(autoEngine, "page", map[string]any{"Value": "<x>"})
	})

	nl2br := func(value string) *pongo2.Value {
		return pongo2.AsSafeValue(strings.ReplaceAll(html.EscapeString(value), "\n", "<br />"))
	}
	funcDir := writeExtViews(".django", map[string]string{"page": `{{ nl2br(Fiber) }}`})
	funcEngine := fdjango.New(funcDir, ".django")
	funcEngine.AddFunc("nl2br", nl2br)
	compareRender("django", "added-function", func() (string, error) {
		return djangoDirectRenderWithGlobals(funcDir, `{{ nl2br(Fiber) }}`, map[string]any{"Fiber": "a\n<b>"}, map[string]any{"nl2br": nl2br})
	}, func() (string, error) {
		return renderDjango(funcEngine, "page", map[string]any{"Fiber": "a\n<b>"})
	})

	escapeViews := map[string]string{
		"off":  `{% autoescape off %}{{ "<script>" }}{% endautoescape %}`,
		"safe": `{{ Value|safe }}`,
	}
	escapeDir := writeExtViews(".django", escapeViews)
	escapeEngine := fdjango.New(escapeDir, ".django")
	compareRender("django", "autoescape-tag-off", func() (string, error) {
		return djangoDirectRender(escapeDir, escapeViews["off"], nil)
	}, func() (string, error) {
		return renderDjango(escapeEngine, "off", nil)
	})
	compareRender("django", "safe-filter", func() (string, error) {
		return djangoDirectRender(escapeDir, escapeViews["safe"], map[string]any{"Value": "<script>"})
	}, func() (string, error) {
		return renderDjango(escapeEngine, "safe", map[string]any{"Value": "<script>"})
	})

	delimEngine := fdjango.New(writeExtViews(".django", map[string]string{"page": `[[ Value ]]`}), ".django")
	delimEngine.Delims("[[", "]]")
	delimOut, delimErr := renderDjango(delimEngine, "page", map[string]any{"Value": "D"})
	info("django", "custom-delimiters-probe", fmt.Sprintf("out=%q err=%v", delimOut, delimErr))

	mapfs := fstest.MapFS{"index.django": &fstest.MapFile{Data: []byte(`<h1>{{ Title }}</h1>`)}}
	fsEngine := fdjango.NewFileSystem(http.FS(mapfs), ".django")
	compareRender("django", "embedfs-httpfs", func() (string, error) { return "<h1>E</h1>", nil }, func() (string, error) {
		return renderDjango(fsEngine, "index", map[string]any{"Title": "E"})
	})

	forwardFS := fstest.MapFS{
		"views/index.django":           &fstest.MapFile{Data: []byte(`{% include "partials/header.django" %}<h1>{{ Title }}</h1>`)},
		"views/partials/header.django": &fstest.MapFile{Data: []byte(`<h2>H</h2>`)},
	}
	forwardEngine := fdjango.NewPathForwardingFileSystem(http.FS(forwardFS), "/views", ".django")
	compareRender("django", "embedfs-path-forwarding-include", func() (string, error) { return "<h2>H</h2><h1>E</h1>", nil }, func() (string, error) {
		return renderDjango(forwardEngine, "index", map[string]any{"Title": "E"})
	})

	reloadDir := writeExtViews(".django", map[string]string{"page": `one`})
	reloadEngine := fdjango.New(reloadDir, ".django")
	reloadEngine.Reload(true)
	firstOut, _ := renderDjango(reloadEngine, "page", nil)
	overwriteView(reloadDir, "page", ".django", `two`)
	secondOut, _ := renderDjango(reloadEngine, "page", nil)
	if firstOut == "one" && secondOut == "two" {
		pass("django", "reload-on", "one then two")
	} else {
		diff("django", "reload-on", fmt.Sprintf("first=%q second=%q", firstOut, secondOut))
	}

	brokenDir := writeExtViews(".django", map[string]string{"broken": `{% if %}`, "good": `ok`})
	brokenEngine := fdjango.New(brokenDir, ".django")
	brokenOut, brokenErr := renderDjango(brokenEngine, "broken", nil)
	goodOut, goodErr := renderDjango(brokenEngine, "good", nil)
	if brokenErr != nil {
		info("django", "broken-template-error", fmt.Sprintf("brokenErr=%v goodOut=%q goodErr=%v", brokenErr, goodOut, goodErr))
	} else {
		diff("django", "broken-template-error", fmt.Sprintf("broken rendered %q", brokenOut))
	}

	recoveryDir := writeExtViews(".django", map[string]string{"page": `{% if %}`})
	recoveryEngine := fdjango.New(recoveryDir, ".django")
	recoveryEngine.Reload(true)
	checkBrokenRecovery("django", recoveryEngine, recoveryDir, "page", ".django", `fixed`)

	concurrentRender("django", "race-many-requests", 80, func(int) error {
		var buf bytes.Buffer
		return engine.Render(&buf, "page", binding, "layout")
	})

	pongo2.SetAutoescape(true)
	randomTemplate, randomErr := pongo2.FromString(`{{ Value }}`)
	if randomErr != nil {
		diff("django", "random-bindings", "direct parse: "+randomErr.Error())
		return
	}
	randomCompare("django", cases, func(v any) (string, error) {
		return renderDjango(engine, "random", map[string]any{"Value": v})
	}, func(v any) (string, error) {
		return randomTemplate.Execute(pongo2.Context{"Value": v})
	})
	pongo2.SetAutoescape(true)
}
