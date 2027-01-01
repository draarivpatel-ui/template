package main

import (
	"bytes"
	"fmt"
	"reflect"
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
