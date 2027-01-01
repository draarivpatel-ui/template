package main

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"sync"
)

func executeTemplateLike(fn func(ioWriter, any) error, binding any) (string, error) {
	var buf bytes.Buffer
	err := fn(&buf, binding)
	return buf.String(), err
}

func compareRender(engine, name string, direct, wrapped func() (string, error)) {
	want, wantErr := safely(direct)
	got, gotErr := safely(wrapped)
	compareOut(engine, name, want, got, wantErr, gotErr)
}

type ioWriter interface {
	Write([]byte) (int, error)
}

func mapEntries(binding any) map[string]any {
	val := reflect.ValueOf(binding)
	for val.IsValid() && (val.Kind() == reflect.Pointer || val.Kind() == reflect.Interface) && !val.IsNil() {
		val = val.Elem()
	}
	if !val.IsValid() || val.Kind() != reflect.Map || val.Type().Key().Kind() != reflect.String {
		return nil
	}
	out := make(map[string]any, val.Len())
	iter := val.MapRange()
	for iter.Next() {
		out[iter.Key().String()] = iter.Value().Interface()
	}
	return out
}

func checkBrokenRecovery(engineName string, engine readmeEngine, dir, name, ext, fixed string) {
	var buf bytes.Buffer
	firstErr := engine.Render(&buf, name, nil)
	overwriteView(dir, name, ext, fixed)
	buf.Reset()
	secondErr := engine.Render(&buf, name, nil)
	if firstErr != nil && secondErr == nil && strings.Contains(buf.String(), "fixed") {
		pass(engineName, "broken-then-next-request", "first error, repaired template rendered")
		return
	}
	diff(engineName, "broken-then-next-request", fmt.Sprintf("first=%v second=%v out=%q", firstErr, secondErr, buf.String()))
}

func concurrentRender(engine, name string, rounds int, render func(int) error) {
	errs := make([]error, rounds)
	var wg sync.WaitGroup
	for i := range rounds {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = render(i)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			diff(engine, name, fmt.Sprintf("render %d: %v", i, err))
			return
		}
	}
	pass(engine, name, fmt.Sprintf("%d concurrent renders", rounds))
}
