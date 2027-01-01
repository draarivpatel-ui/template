package main

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing/fstest"

	fhandlebars "github.com/gofiber/template/handlebars/v3"
	"github.com/mailgun/raymond/v2"
)

var handlebarsViews = map[string]string{
	"page":            `{{> 'partials/header'}}<h1>{{Title}}</h1>{{> 'partials/footer'}}`,
	"unquoted":        `{{> partials/header}}`,
	"partials/header": `<h2>H{{Title}}</h2>`,
	"partials/footer": `<h2>F</h2>`,
	"layout":          `<html><body>{{embed}}</body></html>`,
	"struct":          `{{Title}}:{{Number}}`,
	"random":          `{{Value}}`,
	"func":            `{{shout Value}}`,
	"errors/404":      `<h1>{{Error}}</h1>`,
	"same/name":       `<b>one</b>`,
	"other/same/name": `<b>two</b>`,
}

func raymondTemplate(name string, files map[string]string, helpers map[string]any) (*raymond.Template, error) {
	tmpl, err := raymond.Parse(files[name])
	if err != nil {
		return nil, err
	}
	if helpers != nil {
		tmpl.RegisterHelpers(helpers)
	}
	for partial, src := range files {
		if strings.HasPrefix(partial, "partials/") {
			pt, err := raymond.Parse(src)
			if err != nil {
				return nil, err
			}
			tmpl.RegisterPartialTemplate(partial, pt)
		}
	}
	return tmpl, nil
}

func raymondRender(name string, files map[string]string, binding any, helpers map[string]any) (string, error) {
	tmpl, err := raymondTemplate(name, files, helpers)
	if err != nil {
		return "", err
	}
	return tmpl.Exec(binding)
}

func renderHandlebars(engine *fhandlebars.Engine, name string, binding any, layout ...string) (string, error) {
	var buf bytes.Buffer
	err := engine.Render(&buf, name, binding, layout...)
	return buf.String(), err
}

func checkHandlebars(cases []any) {
	engine := fhandlebars.New(writeExtViews(".hbs", handlebarsViews), ".hbs")
	shout := func(v any) string { return strings.ToUpper(fmt.Sprint(v)) }
	engine.AddFunc("shout", shout)
	helpers := map[string]any{"shout": shout}
	binding := namedMap{"Title": "<Hello>", "Error": "404", "Value": "é"}

	compareRender("handlebars", "quoted-partial-subfolder", func() (string, error) {
		return raymondRender("page", handlebarsViews, binding, helpers)
	}, func() (string, error) {
		return renderHandlebars(engine, "page", binding)
	})
	compareRender("handlebars", "unquoted-partial-subfolder", func() (string, error) {
		return raymondRender("unquoted", handlebarsViews, binding, helpers)
	}, func() (string, error) {
		return renderHandlebars(engine, "unquoted", binding)
	})
	compareRender("handlebars", "two-files-one-name", func() (string, error) { return "<b>two</b>", nil }, func() (string, error) {
		return renderHandlebars(engine, "other/same/name", nil)
	})
	compareRender("handlebars", "struct-binding", func() (string, error) {
		return raymondRender("struct", handlebarsViews, person{Title: "<T>", Number: 3}, helpers)
	}, func() (string, error) {
		return renderHandlebars(engine, "struct", person{Title: "<T>", Number: 3})
	})
	compareRender("handlebars", "added-function", func() (string, error) {
		return raymondRender("func", handlebarsViews, map[string]any{"Value": "abc"}, helpers)
	}, func() (string, error) {
		return renderHandlebars(engine, "func", map[string]any{"Value": "abc"})
	})

	page, err := raymondRender("page", handlebarsViews, binding, helpers)
	if err != nil {
		diff("handlebars", "layout", "direct page: "+err.Error())
	} else {
		layoutBind := map[string]any{"Title": binding["Title"], "embed": raymond.SafeString(page)}
		want, wantErr := raymondRender("layout", handlebarsViews, layoutBind, helpers)
		compareRender("handlebars", "layout", func() (string, error) { return want, wantErr }, func() (string, error) {
			return renderHandlebars(engine, "page", binding, "layout")
		})
	}

	delimEngine := fhandlebars.New(writeExtViews(".hbs", map[string]string{"page": `<% Value %>`}), ".hbs")
	delimEngine.Delims("<%", "%>")
	delimOut, delimErr := renderHandlebars(delimEngine, "page", map[string]any{"Value": "D"})
	info("handlebars", "custom-delimiters-probe", fmt.Sprintf("out=%q err=%v", delimOut, delimErr))

	mapfs := fstest.MapFS{"index.hbs": &fstest.MapFile{Data: []byte(`<h1>{{Title}}</h1>`)}}
	fsEngine := fhandlebars.NewFileSystem(http.FS(mapfs), ".hbs")
	compareRender("handlebars", "embedfs-httpfs", func() (string, error) { return "<h1>E</h1>", nil }, func() (string, error) {
		return renderHandlebars(fsEngine, "index", map[string]any{"Title": "E"})
	})

	reloadDir := writeExtViews(".hbs", map[string]string{"page": `one`})
	reloadEngine := fhandlebars.New(reloadDir, ".hbs")
	reloadEngine.Reload(true)
	firstOut, _ := renderHandlebars(reloadEngine, "page", nil)
	overwriteView(reloadDir, "page", ".hbs", `two`)
	secondOut, _ := renderHandlebars(reloadEngine, "page", nil)
	if firstOut == "one" && secondOut == "two" {
		pass("handlebars", "reload-on", "one then two")
	} else {
		diff("handlebars", "reload-on", fmt.Sprintf("first=%q second=%q", firstOut, secondOut))
	}

	brokenDir := writeExtViews(".hbs", map[string]string{"broken": `{{#if}}`, "good": `ok`})
	brokenEngine := fhandlebars.New(brokenDir, ".hbs")
	brokenOut, brokenErr := renderHandlebars(brokenEngine, "broken", nil)
	goodOut, goodErr := renderHandlebars(brokenEngine, "good", nil)
	if brokenErr != nil {
		info("handlebars", "broken-template-error", fmt.Sprintf("brokenErr=%v goodOut=%q goodErr=%v", brokenErr, goodOut, goodErr))
	} else {
		diff("handlebars", "broken-template-error", fmt.Sprintf("broken rendered %q", brokenOut))
	}

	recoveryDir := writeExtViews(".hbs", map[string]string{"page": `{{#if}}`})
	recoveryEngine := fhandlebars.New(recoveryDir, ".hbs")
	recoveryEngine.Reload(true)
	checkBrokenRecovery("handlebars", recoveryEngine, recoveryDir, "page", ".hbs", `fixed`)

	concurrentRender("handlebars", "race-many-requests", 80, func(int) error {
		var buf bytes.Buffer
		return engine.Render(&buf, "page", binding, "layout")
	})

	randomTemplate, randomErr := raymond.Parse(`{{Value}}`)
	if randomErr != nil {
		diff("handlebars", "random-bindings", "direct parse: "+randomErr.Error())
		return
	}
	randomCompare("handlebars", cases, func(v any) (string, error) {
		return renderHandlebars(engine, "random", map[string]any{"Value": v})
	}, func(v any) (string, error) {
		return randomTemplate.Exec(map[string]any{"Value": v})
	})
}
