package domain

import (
	"archive/zip"
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path"
	"sort"
	"strings"
)

const maxExpanded = 32 << 20

func inspectZIP(b []byte, needMain bool) Result {
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return Result{false, []string{"Invalid ZIP archive"}}
	}
	if len(z.File) > 2000 {
		return Result{false, []string{"Too many ZIP entries"}}
	}

	files := map[string][]byte{}
	remaining := int64(maxExpanded)
	for _, f := range z.File {
		n := f.Name
		if f.FileInfo().IsDir() {
			n = strings.TrimSuffix(n, "/")
			if n == "" ||
				n == "." ||
				strings.Contains(n, "\\") ||
				path.IsAbs(n) ||
				path.Clean(n) != n ||
				n == ".." ||
				strings.HasPrefix(n, "../") {
				return Result{false, []string{"Unsupported ZIP directory: " + f.Name}}
			}
			continue
		}
		if strings.Contains(n, "\\") ||
			path.IsAbs(n) ||
			path.Clean(n) != n ||
			n == ".." ||
			strings.HasPrefix(n, "../") ||
			!f.Mode().IsRegular() {
			return Result{false, []string{"Unsupported ZIP entry: " + n}}
		}
		if _, ok := files[n]; ok {
			return Result{false, []string{"Duplicate ZIP entry: " + n}}
		}
		if f.UncompressedSize64 > uint64(remaining) {
			return Result{false, []string{"Expanded ZIP exceeds 32 MiB"}}
		}
		rc, e := f.Open()
		if e != nil {
			return Result{false, []string{"Cannot open ZIP entry: " + n}}
		}
		data, e := io.ReadAll(io.LimitReader(rc, remaining+1))
		rc.Close()
		if e != nil || int64(len(data)) > remaining {
			return Result{false, []string{"Invalid or oversized ZIP entry: " + n}}
		}
		remaining -= int64(len(data))
		files[n] = data
	}

	roots := []string{}
	for n, data := range files {
		if path.Base(n) == "go.mod" && len(bytes.TrimSpace(data)) > 0 {
			roots = append(roots, path.Dir(n))
		}
	}
	if len(roots) != 1 {
		return Result{false, []string{"Expected exactly one nonempty go.mod"}}
	}

	root := roots[0]
	sources, main := 0, false
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)

	for _, n := range names {
		data := files[n]
		if !strings.HasSuffix(n, ".go") ||
			strings.HasSuffix(n, "_test.go") ||
			(root != "." && !strings.HasPrefix(n, root+"/")) {
			continue
		}
		sources++
		f, e := parser.ParseFile(token.NewFileSet(), n, data, 0)
		if e != nil {
			return Result{false, []string{"Go syntax error in " + n}}
		}
		if f.Name.Name == "main" {
			for _, d := range f.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok &&
					fn.Recv == nil &&
					fn.Name.Name == "main" &&
					fn.Type.Params.NumFields() == 0 &&
					(fn.Type.TypeParams == nil || fn.Type.TypeParams.NumFields() == 0) &&
					(fn.Type.Results == nil || fn.Type.Results.NumFields() == 0) &&
					fn.Body != nil {
					main = true
				}
			}
		}
	}

	details := []string{
		"Valid ZIP archive",
		"One nonempty go.mod",
		fmt.Sprintf("Parsed Go source files: %d", sources)}
	if sources == 0 {
		return Result{false, append(details, "No non-test Go source files")}
	}
	if needMain && !main {
		return Result{false, append(details, "No main entry point")}
	}
	if needMain {
		details = append(details, "Main entry point found")
	}
	return Result{true, details}
}
