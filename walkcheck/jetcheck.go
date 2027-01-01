package main

import (
	"bytes"
	"fmt"
	"net/http"
	"testing/fstest"

	cjet "github.com/CloudyKit/jet/v6"
	fjet "github.com/gofiber/template/jet/v3"
)

var jetViews = map[string]string{
	"context": `{{ .Title }}|{{ Title }}`,
	"struct":  `{{ .Title }}:{{ .Number }}`,
	"random":  `{{ Value }}`,
	"page":    `P{{ .Title }}`,
	"layout":  `L[{{ embed() }}]L`,
}

func jetDirectSet(files map[string]string, opts ...cjet.Option) *cjet.Set {
	loader := cjet.NewInMemLoader()
	for name, src := range files {
		loader.Set(name, src)
	}
	opts = append([]cjet.Option{cjet.WithTemplateNameExtensions([]string{""})}, opts...)
	return cjet.NewSet(loader, opts...)
}

func jetVarMap(binding any) cjet.VarMap {
	vars := make(cjet.VarMap)
	for key, value := range mapEntries(binding) {
		vars.Set(key, value)
	}
	return vars
}

func jetDirectRender(set *cjet.Set, name string, binding any) (string, error) {
	tmpl, err := set.GetTemplate(name)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	err = tmpl.Execute(&buf, jetVarMap(binding), binding)
	return buf.String(), err
}

func renderJet(engine *fjet.Engine, name string, binding any, layout ...string) (string, error) {
	var buf bytes.Buffer
	err := engine.Render(&buf, name, binding, layout...)
	return buf.String(), err
}

func checkJet(cases []any) {
	engine := fjet.New(writeExtViews(".jet", jetViews), ".jet")
	set := jetDirectSet(jetViews)
	binding := namedMap{"Title": "<Hello>", "Value": "é"}

	compareRender("jet", "map-as-context-and-vars", func() (string, error) {
		return jetDirectRender(set, "context", binding)
	}, func() (string, error) {
		return renderJet(engine, "context", binding)
	})
	compareRender("jet", "struct-binding-context", func() (string, error) {
		return jetDirectRender(set, "struct", person{Title: "<T>", Number: 3})
	}, func() (string, error) {
		return renderJet(engine, "struct", person{Title: "<T>", Number: 3})
	})
	page, err := jetDirectRender(set, "page", binding)
	if err != nil {
		diff("jet", "layout-context", "direct page: "+err.Error())
	} else {
		compareRender("jet", "layout-context", func() (string, error) { return "L[" + page + "]L", nil }, func() (string, error) {
			return renderJet(engine, "page", binding, "layout")
		})
	}

	delimViews := map[string]string{"page": `[[ Title ]]`}
	delimEngine := fjet.New(writeExtViews(".jet", delimViews), ".jet")
	delimEngine.Delims("[[", "]]")
	delimSet := jetDirectSet(delimViews, cjet.WithDelims("[[", "]]"))
	compareRender("jet", "custom-delimiters", func() (string, error) {
		return jetDirectRender(delimSet, "page", binding)
	}, func() (string, error) {
		return renderJet(delimEngine, "page", binding)
	})

	mapfs := fstest.MapFS{"index.jet": &fstest.MapFile{Data: []byte(`<h1>{{ Title }}</h1>`)}}
	fsEngine := fjet.NewFileSystem(http.FS(mapfs), ".jet")
	compareRender("jet", "embedfs-httpfs", func() (string, error) { return "<h1>E</h1>", nil }, func() (string, error) {
		return renderJet(fsEngine, "index", map[string]any{"Title": "E"})
	})

	reloadDir := writeExtViews(".jet", map[string]string{"page": `one`})
	reloadEngine := fjet.New(reloadDir, ".jet")
	reloadEngine.Reload(true)
	firstOut, _ := renderJet(reloadEngine, "page", nil)
	overwriteView(reloadDir, "page", ".jet", `two`)
	secondOut, _ := renderJet(reloadEngine, "page", nil)
	if firstOut == "one" && secondOut == "two" {
		pass("jet", "reload-on", "one then two")
	} else {
		diff("jet", "reload-on", fmt.Sprintf("first=%q second=%q", firstOut, secondOut))
	}
	noReloadDir := writeExtViews(".jet", map[string]string{"page": `one`})
	noReloadEngine := fjet.New(noReloadDir, ".jet")
	firstOut, _ = renderJet(noReloadEngine, "page", nil)
	overwriteView(noReloadDir, "page", ".jet", `two`)
	secondOut, _ = renderJet(noReloadEngine, "page", nil)
	if firstOut == "one" && secondOut == "one" {
		pass("jet", "reload-off", "one then one")
	} else {
		diff("jet", "reload-off", fmt.Sprintf("first=%q second=%q", firstOut, secondOut))
	}

	brokenDir := writeExtViews(".jet", map[string]string{"broken": `{{ if }}`, "good": `ok`})
	brokenEngine := fjet.New(brokenDir, ".jet")
	brokenOut, brokenErr := renderJet(brokenEngine, "broken", nil)
	goodOut, goodErr := renderJet(brokenEngine, "good", nil)
	if brokenErr != nil {
		info("jet", "broken-template-error", fmt.Sprintf("brokenErr=%v goodOut=%q goodErr=%v", brokenErr, goodOut, goodErr))
	} else {
		diff("jet", "broken-template-error", fmt.Sprintf("broken rendered %q", brokenOut))
	}

	recoveryDir := writeExtViews(".jet", map[string]string{"page": `{{ if }}`})
	recoveryEngine := fjet.New(recoveryDir, ".jet")
	recoveryEngine.Reload(true)
	checkBrokenRecovery("jet", recoveryEngine, recoveryDir, "page", ".jet", `fixed`)

	concurrentRender("jet", "race-many-requests", 80, func(int) error {
		var buf bytes.Buffer
		return engine.Render(&buf, "context", binding, "layout")
	})

	randomCompare("jet", cases, func(v any) (string, error) {
		return renderJet(engine, "random", map[string]any{"Value": v})
	}, func(v any) (string, error) {
		return jetDirectRender(set, "random", map[string]any{"Value": v})
	})
}
