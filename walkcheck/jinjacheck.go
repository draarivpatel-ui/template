package main

import (
	"bytes"
	"fmt"
	"net/http"
	"testing/fstest"

	fjinja "github.com/gofiber/template/jinja"
	"github.com/nikolalohinski/gonja/v2"
	"github.com/nikolalohinski/gonja/v2/builtins"
	"github.com/nikolalohinski/gonja/v2/config"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/nikolalohinski/gonja/v2/loaders"
)

var jinjaViews = map[string]string{
	"page":            `{% include "partials/header.jinja" %}<h1>{{ Title }}</h1>{% include "partials/footer.jinja" %}`,
	"partials/header": `<h2>H{{ Title }}</h2>`,
	"partials/footer": `<h2>F</h2>`,
	"layout":          `<html><body>{{ embed }}</body></html>`,
	"random":          `{{ Value }}`,
	"ancestor":        `<a>{% block body %}A{% endblock %}</a>`,
	"descendant":      `{% extends "ancestor.jinja" %}{% block body %}D{{ Title }}{% endblock %}`,
	"same/name":       `<b>one</b>`,
	"other/same/name": `<b>two</b>`,
}

func jinjaDirectRenderFiles(files map[string]string, name string, binding any, autoescape bool) (string, error) {
	content := map[string]string{}
	for key, src := range files {
		content["/"+key+".jinja"] = src
	}
	loader, err := loaders.NewMemoryLoader(content)
	if err != nil {
		return "", err
	}
	cfg := config.New()
	cfg.AutoEscape = autoescape
	env := &exec.Environment{
		Context:           gonja.DefaultContext.Inherit(),
		Filters:           builtins.Filters,
		Tests:             builtins.Tests,
		ControlStructures: builtins.ControlStructures,
		Methods:           builtins.Methods,
	}
	tmpl, err := exec.NewTemplate("/"+name+".jinja", cfg, loader, env)
	if err != nil {
		return "", err
	}
	return tmpl.ExecuteToString(exec.NewContext(mapEntries(binding)))
}

func renderJinja(engine *fjinja.Engine, name string, binding any, layout ...string) (string, error) {
	var buf bytes.Buffer
	err := engine.Render(&buf, name, binding, layout...)
	return buf.String(), err
}

func checkJinja(cases []any) {
	engine := fjinja.New(writeExtViews(".jinja", jinjaViews), ".jinja")
	binding := namedMap{"Title": "<Hello>", "Value": "é"}

	compareRender("jinja", "include-subfolder", func() (string, error) {
		return jinjaDirectRenderFiles(jinjaViews, "page", binding, true)
	}, func() (string, error) {
		return renderJinja(engine, "page", binding)
	})
	compareRender("jinja", "template-inheritance", func() (string, error) {
		return jinjaDirectRenderFiles(jinjaViews, "descendant", binding, true)
	}, func() (string, error) {
		return renderJinja(engine, "descendant", binding)
	})
	compareRender("jinja", "two-files-one-name", func() (string, error) { return "<b>two</b>", nil }, func() (string, error) {
		return renderJinja(engine, "other/same/name", nil)
	})

	page, err := jinjaDirectRenderFiles(jinjaViews, "page", binding, true)
	if err != nil {
		diff("jinja", "layout", "direct page: "+err.Error())
	} else {
		compareRender("jinja", "layout", func() (string, error) { return "<html><body>" + page + "</body></html>", nil }, func() (string, error) {
			return renderJinja(engine, "page", binding, "layout")
		})
	}

	delimViews := map[string]string{"page": `[[ Value ]]`}
	delimEngine := fjinja.New(writeExtViews(".jinja", delimViews), ".jinja")
	delimEngine.Delims("[[", "]]")
	compareRender("jinja", "custom-variable-delimiters", func() (string, error) {
		content := map[string]string{"/page.jinja": `[[ Value ]]`}
		loader, err := loaders.NewMemoryLoader(content)
		if err != nil {
			return "", err
		}
		cfg := config.New()
		cfg.AutoEscape = true
		cfg.VariableStartString = "[["
		cfg.VariableEndString = "]]"
		env := &exec.Environment{Context: gonja.DefaultContext.Inherit(), Filters: builtins.Filters, Tests: builtins.Tests, ControlStructures: builtins.ControlStructures, Methods: builtins.Methods}
		tmpl, err := exec.NewTemplate("/page.jinja", cfg, loader, env)
		if err != nil {
			return "", err
		}
		return tmpl.ExecuteToString(exec.NewContext(map[string]any{"Value": "D"}))
	}, func() (string, error) {
		return renderJinja(delimEngine, "page", map[string]any{"Value": "D"})
	})

	autoEngine := fjinja.New(writeExtViews(".jinja", map[string]string{"page": `{{ Value }}`}), ".jinja")
	autoEngine.SetAutoEscape(false)
	compareRender("jinja", "autoescape-off", func() (string, error) {
		return jinjaDirectRenderFiles(map[string]string{"page": `{{ Value }}`}, "page", map[string]any{"Value": "<x>"}, false)
	}, func() (string, error) {
		return renderJinja(autoEngine, "page", map[string]any{"Value": "<x>"})
	})

	isAdmin := func(user string) bool { return user == "admin" }
	funcViews := map[string]string{"page": `{% if isAdmin(User) %}admin{% else %}user{% endif %}`}
	funcEngine := fjinja.New(writeExtViews(".jinja", funcViews), ".jinja")
	funcEngine.AddFunc("isAdmin", isAdmin)
	compareRender("jinja", "added-function", func() (string, error) {
		content := map[string]string{"/page.jinja": funcViews["page"]}
		loader, err := loaders.NewMemoryLoader(content)
		if err != nil {
			return "", err
		}
		cfg := config.New()
		cfg.AutoEscape = true
		env := &exec.Environment{
			Context:           gonja.DefaultContext.Inherit().Update(exec.NewContext(map[string]any{"isAdmin": isAdmin})),
			Filters:           builtins.Filters,
			Tests:             builtins.Tests,
			ControlStructures: builtins.ControlStructures,
			Methods:           builtins.Methods,
		}
		tmpl, err := exec.NewTemplate("/page.jinja", cfg, loader, env)
		if err != nil {
			return "", err
		}
		return tmpl.ExecuteToString(exec.NewContext(map[string]any{"User": "admin"}))
	}, func() (string, error) {
		return renderJinja(funcEngine, "page", map[string]any{"User": "admin"})
	})

	mapfs := fstest.MapFS{"index.jinja": &fstest.MapFile{Data: []byte(`<h1>{{ Title }}</h1>`)}}
	fsEngine := fjinja.NewFileSystem(http.FS(mapfs), ".jinja")
	compareRender("jinja", "embedfs-httpfs", func() (string, error) { return "<h1>E</h1>", nil }, func() (string, error) {
		return renderJinja(fsEngine, "index", map[string]any{"Title": "E"})
	})

	reloadDir := writeExtViews(".jinja", map[string]string{"page": `one`})
	reloadEngine := fjinja.New(reloadDir, ".jinja")
	reloadEngine.Reload(true)
	firstOut, _ := renderJinja(reloadEngine, "page", nil)
	overwriteView(reloadDir, "page", ".jinja", `two`)
	secondOut, _ := renderJinja(reloadEngine, "page", nil)
	if firstOut == "one" && secondOut == "two" {
		pass("jinja", "reload-on", "one then two")
	} else {
		diff("jinja", "reload-on", fmt.Sprintf("first=%q second=%q", firstOut, secondOut))
	}

	brokenDir := writeExtViews(".jinja", map[string]string{"broken": `{% if %}`, "good": `ok`})
	brokenEngine := fjinja.New(brokenDir, ".jinja")
	brokenOut, brokenErr := renderJinja(brokenEngine, "broken", nil)
	goodOut, goodErr := renderJinja(brokenEngine, "good", nil)
	if brokenErr != nil {
		info("jinja", "broken-template-error", fmt.Sprintf("brokenErr=%v goodOut=%q goodErr=%v", brokenErr, goodOut, goodErr))
	} else {
		diff("jinja", "broken-template-error", fmt.Sprintf("broken rendered %q", brokenOut))
	}

	recoveryDir := writeExtViews(".jinja", map[string]string{"page": `{% if %}`})
	recoveryEngine := fjinja.New(recoveryDir, ".jinja")
	recoveryEngine.Reload(true)
	checkBrokenRecovery("jinja", recoveryEngine, recoveryDir, "page", ".jinja", `fixed`)

	concurrentRender("jinja", "race-many-requests", 80, func(int) error {
		var buf bytes.Buffer
		return engine.Render(&buf, "page", binding, "layout")
	})

	randomCompare("jinja", cases, func(v any) (string, error) {
		return renderJinja(engine, "random", map[string]any{"Value": v})
	}, func(v any) (string, error) {
		return jinjaDirectRenderFiles(jinjaViews, "random", map[string]any{"Value": v}, true)
	})
}
