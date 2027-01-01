package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	face "github.com/gofiber/template/ace/v3"
	famber "github.com/gofiber/template/amber/v3"
	fdjango "github.com/gofiber/template/django/v4"
	fhandlebars "github.com/gofiber/template/handlebars/v3"
	fhtml "github.com/gofiber/template/html/v3"
	fjet "github.com/gofiber/template/jet/v3"
	fjinja "github.com/gofiber/template/jinja"
	fmustache "github.com/gofiber/template/mustache/v3"
	fpug "github.com/gofiber/template/pug/v3"
	fslim "github.com/gofiber/template/slim/v3"
)

type readmeEngine interface {
	Render(io.Writer, string, any, ...string) error
}

func checkREADMEExamples() {
	examples := []struct {
		engine string
		module string
		make   func() readmeEngine
	}{
		{"ace", "ace", func() readmeEngine { return face.New("./views", ".ace") }},
		{"amber", "amber", func() readmeEngine { return famber.New("./views", ".amber") }},
		{"django", "django", func() readmeEngine { return fdjango.New("./views", ".django") }},
		{"handlebars", "handlebars", func() readmeEngine { return fhandlebars.New("./views", ".hbs") }},
		{"html", "html", func() readmeEngine { return fhtml.New("./views", ".html") }},
		{"jet", "jet", func() readmeEngine { return fjet.New("./views", ".jet") }},
		{"jinja", "jinja", func() readmeEngine { return fjinja.New("./views", ".jinja") }},
		{"mustache", "mustache", func() readmeEngine { return fmustache.New("./views", ".mustache") }},
		{"pug", "pug", func() readmeEngine { return fpug.New("./views", ".pug") }},
		{"slim", "slim", func() readmeEngine { return fslim.New("./views", ".slim") }},
	}
	for _, example := range examples {
		readmeExample(example.engine, example.module, example.make)
	}
}

func copyREADMEViews(module string) (string, error) {
	extensions := map[string]string{
		"ace": "ace", "amber": "amber", "django": "django", "handlebars": "hbs", "html": "html",
		"jet": "jet", "jinja": "jinja", "mustache": "mustache", "pug": "pug", "slim": "slim",
	}
	ext := extensions[module]
	root, err := os.MkdirTemp("", "gtpl-readme-")
	if err != nil {
		return "", err
	}
	files := []string{
		"index." + ext,
		"partials/header." + ext,
		"partials/footer." + ext,
		"layouts/main." + ext,
	}
	if module == "pug" {
		files = append(files, "partials/meta."+ext)
	}
	for _, name := range files {
		body, err := os.ReadFile("../" + module + "/views/" + name)
		if err != nil {
			return "", err
		}
		path := root + string(os.PathSeparator) + "views" + string(os.PathSeparator) + strings.ReplaceAll(name, "/", string(os.PathSeparator))
		if err := os.MkdirAll(path[:strings.LastIndex(path, string(os.PathSeparator))], 0o700); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, body, 0o600); err != nil {
			return "", err
		}
	}
	return root, nil
}

func readmeExample(engineName, module string, makeEngine func() readmeEngine) {
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	root, err := copyREADMEViews(module)
	if err != nil {
		diff(engineName, "readme-example", "copy example: "+err.Error())
		return
	}
	if err := os.Chdir(root); err != nil {
		diff(engineName, "readme-example", "enter example: "+err.Error())
		return
	}
	defer func() {
		if err := os.Chdir(cwd); err != nil {
			panic(err)
		}
	}()

	binding := map[string]any{"Title": "Hello, World!"}
	for _, layout := range [][]string{nil, {"layouts/main"}} {
		var buf bytes.Buffer
		err := makeEngine().Render(&buf, "index", binding, layout...)
		label := "readme-example"
		if len(layout) != 0 {
			label = "readme-layout-example"
		}
		if err != nil {
			diff(engineName, label, fmt.Sprintf("render error: %v", err))
			continue
		}
		if !strings.Contains(buf.String(), "Hello, World!") {
			diff(engineName, label, fmt.Sprintf("missing rendered binding in %q", buf.String()))
			continue
		}
		pass(engineName, label, fmt.Sprintf("%d bytes", buf.Len()))
	}
}
