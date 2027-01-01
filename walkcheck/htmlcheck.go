package main

import (
	"bytes"
	"fmt"
	htemplate "html/template"
	"net/http"
	"os"
	"strings"
	"testing/fstest"

	fhtml "github.com/gofiber/template/html/v3"
)

var htmlViews = map[string]string{
	"page":            `{{ template "partials/header" . }}<h1>{{ .Title }}</h1>{{ template "partials/footer" . }}`,
	"partials/header": `<h2>H{{ .Title }}</h2>`,
	"partials/footer": `<h2>F</h2>`,
	"same/name":       `<b>one</b>`,
	"other/same/name": `<b>two</b>`,
	"layout":          `<html><body>{{embed}}</body></html>`,
	"inner":           `<inner>{{embed}}</inner>`,
	"outer":           `<outer>{{embed}}</outer>`,
	"struct":          `{{ .Title }}:{{ .Number }}`,
	"dotkey":          `{{ index . "dot.key" }}`,
	"random":          `{{ .Value }}`,
	"func":            `{{ shout .Value }}`,
	"funcmap":         `{{ lower .Value }}`,
	"errors/404":      `<h1>{{ .Error }}</h1>`,
}

func htmlDirectSet(funcs htemplate.FuncMap) (*htemplate.Template, error) {
	set := htemplate.New("/")
	set.Funcs(htemplate.FuncMap{"embed": func() string { return "" }})
	set.Funcs(funcs)
	for name, src := range htmlViews {
		if _, err := set.New(name).Parse(src); err != nil {
			return nil, err
		}
	}
	return set, nil
}

func htmlDirectRender(set *htemplate.Template, name string, binding any) (string, error) {
	var buf bytes.Buffer
	err := set.ExecuteTemplate(&buf, name, binding)
	return buf.String(), err
}

func checkHTML(cases []any) {
	engine := fhtml.New(writeExtViews(".html", htmlViews), ".html")
	shout := func(v any) string { return strings.ToUpper(fmt.Sprint(v)) }
	lower := func(v any) string { return strings.ToLower(fmt.Sprint(v)) }
	engine.AddFunc("shout", shout)
	engine.AddFuncMap(map[string]any{"lower": lower})
	funcs := htemplate.FuncMap{"shout": shout, "lower": lower}
	set, err := htmlDirectSet(funcs)
	if err != nil {
		diff("html", "direct-compile", err.Error())
		return
	}
	binding := namedMap{"Title": "<Hello>", "Error": "404", "dot.key": "DOT", "Value": "é"}

	compareRender("html", "partials-subfolders", func() (string, error) {
		return htmlDirectRender(set, "page", binding)
	}, func() (string, error) {
		return renderHTML(engine, "page", binding)
	})
	checkHTMLManualLayout(engine, set, binding)
	compareRender("html", "two-files-one-name", func() (string, error) { return "<b>two</b>", nil }, func() (string, error) {
		return renderHTML(engine, "other/same/name", nil)
	})
	compareRender("html", "struct-binding", func() (string, error) {
		return htmlDirectRender(set, "struct", person{Title: "<T>", Number: 3})
	}, func() (string, error) {
		return renderHTML(engine, "struct", person{Title: "<T>", Number: 3})
	})
	compareRender("html", "dotted-key-index", func() (string, error) {
		return htmlDirectRender(set, "dotkey", binding)
	}, func() (string, error) {
		return renderHTML(engine, "dotkey", binding)
	})
	compareRender("html", "added-function", func() (string, error) {
		return htmlDirectRender(set, "func", map[string]any{"Value": "abc"})
	}, func() (string, error) {
		return renderHTML(engine, "func", map[string]any{"Value": "abc"})
	})
	compareRender("html", "added-function-map", func() (string, error) {
		return htmlDirectRender(set, "funcmap", map[string]any{"Value": "ABC"})
	}, func() (string, error) {
		return renderHTML(engine, "funcmap", map[string]any{"Value": "ABC"})
	})

	optionViews := map[string]string{"page": `{{ .Missing }}`}
	optionEngine := fhtml.New(writeExtViews(".html", optionViews), ".html").Option("missingkey=error")
	optionTemplate := htemplate.New("page").Option("missingkey=error")
	optionTemplate = htemplate.Must(optionTemplate.Parse(`{{ .Missing }}`))
	compareRender("html", "template-option-missingkey", func() (string, error) {
		return htmlDirectRender(optionTemplate, "page", map[string]any{})
	}, func() (string, error) {
		return renderHTML(optionEngine, "page", map[string]any{})
	})

	delimViews := map[string]string{"page": `<% .Value %>`}
	delimEngine := fhtml.New(writeExtViews(".html", delimViews), ".html")
	delimEngine.Delims("<%", "%>")
	dt := htemplate.New("page")
	dt.Delims("<%", "%>")
	dt = htemplate.Must(dt.Parse(`<% .Value %>`))
	compareRender("html", "custom-delimiters", func() (string, error) {
		return htmlDirectRender(dt, "page", map[string]any{"Value": "D"})
	}, func() (string, error) {
		return renderHTML(delimEngine, "page", map[string]any{"Value": "D"})
	})

	mapfs := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(`<h1>{{ .Title }}</h1>`)}}
	fsEngine := fhtml.NewFileSystem(http.FS(mapfs), ".html")
	compareRender("html", "embedfs-httpfs", func() (string, error) { return "<h1>E</h1>", nil }, func() (string, error) {
		return renderHTML(fsEngine, "index", map[string]any{"Title": "E"})
	})

	reloadDir := writeExtViews(".html", map[string]string{"page": `one`})
	reloadEngine := fhtml.New(reloadDir, ".html")
	reloadEngine.Reload(true)
	first := renderHTMLOnly(reloadEngine, "page", nil)
	overwriteView(reloadDir, "page", ".html", `two`)
	second := renderHTMLOnly(reloadEngine, "page", nil)
	if first == "one" && second == "two" {
		pass("html", "reload-on", "one then two")
	} else {
		diff("html", "reload-on", fmt.Sprintf("first=%q second=%q", first, second))
	}
	noReloadDir := writeExtViews(".html", map[string]string{"page": `one`})
	noReloadEngine := fhtml.New(noReloadDir, ".html")
	first = renderHTMLOnly(noReloadEngine, "page", nil)
	overwriteView(noReloadDir, "page", ".html", `two`)
	second = renderHTMLOnly(noReloadEngine, "page", nil)
	if first == "one" && second == "one" {
		pass("html", "reload-off", "one then one")
	} else {
		diff("html", "reload-off", fmt.Sprintf("first=%q second=%q", first, second))
	}

	missingDir := writeExtViews(".html", map[string]string{})
	_ = os.RemoveAll(missingDir)
	missingEngine := fhtml.New(missingDir, ".html")
	var missingBuf bytes.Buffer
	firstErr := missingEngine.Render(&missingBuf, "page", nil)
	if err := os.MkdirAll(missingDir, 0o700); err != nil {
		panic(err)
	}
	overwriteView(missingDir, "page", ".html", `ok`)
	secondOut, secondErr := renderHTML(missingEngine, "page", nil)
	if firstErr != nil && secondErr == nil && secondOut == "ok" {
		pass("html", "missing-then-next-request", firstErr.Error())
	} else {
		diff("html", "missing-then-next-request", fmt.Sprintf("first=%v second=%v out=%q", firstErr, secondErr, secondOut))
	}

	recoveryDir := writeExtViews(".html", map[string]string{"page": `{{`})
	recoveryEngine := fhtml.New(recoveryDir, ".html")
	recoveryEngine.Reload(true)
	checkBrokenRecovery("html", recoveryEngine, recoveryDir, "page", ".html", `fixed`)

	concurrentRender("html", "race-many-requests", 80, func(int) error {
		var buf bytes.Buffer
		return engine.Render(&buf, "page", binding, "layout")
	})

	randomTemplate := htemplate.Must(htemplate.New("random").Parse(`{{ .Value }}`))
	randomCompare("html", cases, func(v any) (string, error) {
		return renderHTML(engine, "random", map[string]any{"Value": v})
	}, func(v any) (string, error) {
		return htmlDirectRender(randomTemplate, "random", map[string]any{"Value": v})
	})
}

func renderHTML(engine *fhtml.Engine, name string, binding any, layout ...string) (string, error) {
	var buf bytes.Buffer
	err := engine.Render(&buf, name, binding, layout...)
	return buf.String(), err
}

func renderHTMLOnly(engine *fhtml.Engine, name string, binding any, layout ...string) string {
	out, _ := renderHTML(engine, name, binding, layout...)
	return out
}

func checkHTMLManualLayout(engine *fhtml.Engine, set *htemplate.Template, binding any) {
	page, err := htmlDirectRender(set, "page", binding)
	if err != nil {
		diff("html", "layout", "direct page: "+err.Error())
		return
	}
	compareRender("html", "layout", func() (string, error) { return "<html><body>" + page + "</body></html>", nil }, func() (string, error) {
		return renderHTML(engine, "page", binding, "layout")
	})
	compareRender("html", "nested-layouts", func() (string, error) { return "<outer><inner>" + page + "</inner></outer>", nil }, func() (string, error) {
		return renderHTML(engine, "page", binding, "inner", "outer")
	})
}
