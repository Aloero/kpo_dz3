package domain

import (
	"archive/zip"
	"bytes"
	"testing"
)

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range files {
		w, e := z.Create(n)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(s)); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}

func TestStrategies(t *testing.T) {
	module := archive(t, map[string]string{
		"go.mod": "module x",
		"lib.go": "package lib\nfunc F() {}"})
	app := archive(t, map[string]string{
		"project/go.mod":      "module x",
		"project/cmd/main.go": "package main\nfunc main() {}"})
	bad := archive(t, map[string]string{
		"go.mod":  "module x",
		"main.go": "package main\nfunc main("})
	traversal := archive(t, map[string]string{
		"../main.go": "package main",
		"go.mod":     "module x"})

	for _, x := range []struct {
		name string
		s    BuildStrategy
		b    []byte
		want bool
	}{
		{"empty", Basic{}, nil, false},
		{"nonempty", Basic{}, []byte("x"), true},
		{"bad zip", GoModule{}, []byte("x"), false},
		{"module", GoModule{}, module, true},
		{"no main", GoApplication{}, module, false},
		{"application", GoApplication{}, app, true},
		{"syntax", GoApplication{}, bad, false},
		{"unsafe path", GoModule{}, traversal, false}} {
		t.Run(x.name, func(t *testing.T) {
			r := x.s.Analyze(x.b)
			if r.Success != x.want || len(r.Details) == 0 {
				t.Fatalf("got %#v want %v", r, x.want)
			}
		})
	}
}
