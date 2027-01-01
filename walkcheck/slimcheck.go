package main

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing/fstest"

	fslim "github.com/gofiber/template/slim/v3"
	"github.com/mattn/go-slim"
)

var slimViews = map[string]string{
	"page":            "== render(\"partials/header.slim\")\nh1 = Title\n== render(\"partials/footer.slim\")\n",
	"partials/header": "h2 H\n",
	"partials/footer": "h2 F\n",
	"layout":          "html\n  body\n    == embed\n",
	"random":          "= Value\n",
	"same/name":       "b one\n",
	"other/same/name": "b two\n",
}

func slimValues(binding any) slim.Values {
	out := slim.Values{}
	for key, value := range mapEntries(binding) {
		out[key] = value
	}
	return out
}

func renderSlim(engine *fslim.Engine, name string, binding any, layout ...string) (string, error) {
	var buf bytes.Buffer
	err := engine.Render(&buf, name, binding, layout...)
	return buf.String(), err
}

func checkSlim(cases []any) {
	dir := writeExtViews(".slim", slimViews)
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	if err := os.Chdir(dir); err != nil {
		panic(err)
	}
	engine := fslim.New(".", ".slim")
	binding := namedMap{"Title": "<Hello>", "Value": "é"}

	compareRender("slim", "partials-subfolder", func() (string, error) {
		tmpl, err := slim.ParseFile("page.slim")
		if err != nil {
			return "", err
		}
		var buf bytes.Buffer
		err = tmpl.Execute(&buf, slimValues(binding))
		return buf.String(), err
	}, func() (string, error) {
		return renderSlim(engine, "page", binding)
	})

	compareRender("slim", "two-files-one-name", func() (string, error) { return "<b>two</b>\n", nil }, func() (string, error) {
		return renderSlim(engine, "other/same/name", nil)
	})

	compareRender("slim", "layout", func() (string, error) {
		pageTemplate, err := slim.ParseFile("page.slim")
		if err != nil {
			return "", err
		}
		var page bytes.Buffer
		if err := pageTemplate.Execute(&page, slimValues(binding)); err != nil {
			return "", err
		}
		layoutTemplate, err := slim.Parse(strings.NewReader(slimViews["layout"]))
		if err != nil {
			return "", err
		}
		var out bytes.Buffer
		err = layoutTemplate.Execute(&out, slim.Values{"embed": page.String()})
		return out.String(), err
	}, func() (string, error) {
		return renderSlim(engine, "page", binding, "layout")
	})

	if err := os.Chdir(cwd); err != nil {
		panic(err)
	}

	structOut, structErr := renderSlim(fslim.New(writeExtViews(".slim", map[string]string{"page": `= Title`}), ".slim"), "page", person{Title: "T"})
	info("slim", "struct-binding-probe", fmt.Sprintf("out=%q err=%v", structOut, structErr))

	mapfs := fstest.MapFS{"index.slim": &fstest.MapFile{Data: []byte("h1 = Title\n")}}
	fsEngine := fslim.NewFileSystem(http.FS(mapfs), ".slim")
	compareRender("slim", "embedfs-httpfs", func() (string, error) {
		tmpl, err := slim.Parse(strings.NewReader("h1 = Title\n"))
		if err != nil {
			return "", err
		}
		var buf bytes.Buffer
		err = tmpl.Execute(&buf, slim.Values{"Title": "E"})
		return buf.String(), err
	}, func() (string, error) {
		return renderSlim(fsEngine, "index", map[string]any{"Title": "E"})
	})

	reloadDir := writeExtViews(".slim", map[string]string{"page": "p one\n"})
	reloadEngine := fslim.New(reloadDir, ".slim")
	reloadEngine.Reload(true)
	firstOut, _ := renderSlim(reloadEngine, "page", nil)
	overwriteView(reloadDir, "page", ".slim", "p two\n")
	secondOut, _ := renderSlim(reloadEngine, "page", nil)
	if strings.Contains(firstOut, "one") && strings.Contains(secondOut, "two") {
		pass("slim", "reload-on", "one then two")
	} else {
		diff("slim", "reload-on", fmt.Sprintf("first=%q second=%q", firstOut, secondOut))
	}

	brokenDir := writeExtViews(".slim", map[string]string{"broken": "= missing(", "good": "| ok\n"})
	brokenEngine := fslim.New(brokenDir, ".slim")
	brokenOut, brokenErr := renderSlim(brokenEngine, "broken", nil)
	goodOut, goodErr := renderSlim(brokenEngine, "good", nil)
	info("slim", "broken-template-error", fmt.Sprintf("brokenOut=%q brokenErr=%v goodOut=%q goodErr=%v", brokenOut, brokenErr, goodOut, goodErr))

	recoveryDir := writeExtViews(".slim", map[string]string{"page": "= missing("})
	recoveryEngine := fslim.New(recoveryDir, ".slim")
	recoveryEngine.Reload(true)
	checkBrokenRecovery("slim", recoveryEngine, recoveryDir, "page", ".slim", "p fixed\n")

	concurrentRender("slim", "race-many-requests", 80, func(int) error {
		var buf bytes.Buffer
		return engine.Render(&buf, "page", binding, "layout")
	})

	randomTemplate, randomErr := slim.Parse(strings.NewReader("= Value\n"))
	if randomErr != nil {
		diff("slim", "random-bindings", "direct parse: "+randomErr.Error())
		return
	}
	randomCompare("slim", cases, func(v any) (string, error) {
		return renderSlim(engine, "random", map[string]any{"Value": v})
	}, func(v any) (string, error) {
		var buf bytes.Buffer
		err := randomTemplate.Execute(&buf, slim.Values{"Value": v})
		return buf.String(), err
	})
}
