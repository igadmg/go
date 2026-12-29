// Command extract prints the generated entity/query accessor signatures of a
// GONE or gogen tree. It reads ecs:"a" tags from -src and filters generated
// methods by them, so user methods and the standard ECS API do not enter the
// differential.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var standard = map[string]bool{
	"Allocate": true, "AllocateBlock": true, "Clear": true,
	"ClearSaveRefs": true, "EcsDesc": true, "EcsFields": true,
	"Free": true, "FreeAll": true, "Enum": true, "Each": true,
	"Get": true, "IsValid": true, "Len": true, "Load": true,
	"Make": true, "Ref": true, "RefFromId": true, "Restore": true,
	"Save": true, "Store": true, "TypeId": true, "TypeName": true,
}

func upper(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func names(root string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	reTag := regexp.MustCompile(`ecs:"([^"]*)"`)
	reField := regexp.MustCompile(`^\s*([A-Za-z_]\w*)\s+`)
	reAlias := regexp.MustCompile(`\ba:\s*([A-Za-z_]\w*)`)
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || (!strings.HasSuffix(path, ".gone") && !strings.HasSuffix(path, ".go")) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		pkg := regexp.MustCompile(`(?m)^package\s+(\w+)`).FindStringSubmatch(string(data))
		if pkg == nil {
			return nil
		}
		p := pkg[1]
		if out[p] == nil {
			out[p] = map[string]bool{}
		}
		for _, line := range strings.Split(string(data), "\n") {
			tm := reTag.FindStringSubmatch(line)
			fm := reField.FindStringSubmatch(line)
			if tm == nil || fm == nil {
				continue
			}
			tag := tm[1]
			if !regexp.MustCompile(`(?:^|[, ])a(?:[,:]|$)`).MatchString(tag) {
				continue
			}
			base := upper(fm[1])
			if am := reAlias.FindStringSubmatch(tag); am != nil {
				base = am[1]
			}
			for _, s := range []string{"", "Set", "Get", "Append", "Delete", "Reset", "With", "Dispose"} {
				out[p][s+base] = true
				out[p][s+base+"Ref"] = true
			}
			out[p][base+"Seq"] = true
		}
		return nil
	})
	return out
}

func typeStr(fset *token.FileSet, e ast.Expr) string {
	if e == nil {
		return ""
	}
	if ft, ok := e.(*ast.FuncType); ok {
		var b strings.Builder
		b.WriteString("func(")
		if ft.Params != nil {
			for i, f := range ft.Params.List {
				if i > 0 {
					b.WriteString(", ")
				}
				n := len(f.Names)
				if n == 0 {
					n = 1
				}
				for j := 0; j < n; j++ {
					if j > 0 {
						b.WriteString(", ")
					}
					b.WriteString(typeStr(fset, f.Type))
				}
			}
		}
		b.WriteString(")")
		if ft.Results != nil {
			var rs []string
			for _, f := range ft.Results.List {
				n := len(f.Names)
				if n == 0 {
					n = 1
				}
				for j := 0; j < n; j++ {
					rs = append(rs, typeStr(fset, f.Type))
				}
			}
			switch len(rs) {
			case 1:
				b.WriteString(" " + rs[0])
			case 2:
				b.WriteString(" (" + strings.Join(rs, ", ") + ")")
			}
		}
		return b.String()
	}
	var buf bytes.Buffer
	_ = format.Node(&buf, fset, e)
	return buf.String()
}

func main() {
	src := flag.String("src", "", "source tree with ecs:\"a\" tags")
	gen := flag.String("gen", "", "generated Go tree")
	flag.Parse()
	allowed := names(*src)
	var lines []string
	fset := token.NewFileSet()
	filepath.Walk(*gen, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil
		}
		pkg := f.Name.Name
		for _, d := range f.Decls {
			if gd, ok := d.(*ast.GenDecl); ok {
				for _, sp := range gd.Specs {
					ts, ok := sp.(*ast.TypeSpec)
					if !ok {
						continue
					}
					if it, ok := ts.Type.(*ast.InterfaceType); ok && strings.HasSuffix(ts.Name.Name, "StorageI") {
						recv := strings.TrimSuffix(ts.Name.Name, "I")
						for _, m := range it.Methods.List {
							fd, ok := m.Type.(*ast.FuncType)
							if !ok || len(m.Names) == 0 || !ast.IsExported(m.Names[0].Name) {
								continue
							}
							line := fmt.Sprintf("func (%s.%s) %s%s", pkg, recv, m.Names[0].Name, strings.TrimPrefix(typeStr(fset, fd), "func"))
							lines = append(lines, line)
						}
						continue
					}
					if !strings.HasSuffix(ts.Name.Name, "Dto") {
						continue
					}
					st, ok := ts.Type.(*ast.StructType)
					if !ok || st.Fields == nil {
						continue
					}
					var fields []string
					for _, fl := range st.Fields.List {
						typ := typeStr(fset, fl.Type)
						n := len(fl.Names)
						if n == 0 {
							fields = append(fields, typ)
							continue
						}
						for _, name := range fl.Names {
							fields = append(fields, name.Name+" "+typ)
						}
					}
					line := fmt.Sprintf("type %s.%s struct { %s }", pkg, ts.Name.Name, strings.Join(fields, "; "))
					line = strings.ReplaceAll(line, "world_", "world")
					line = strings.ReplaceAll(line, "XY", "xy")
					lines = append(lines, line)
				}
			}
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || len(fd.Recv.List) == 0 {
				continue
			}
			recv := strings.TrimPrefix(typeStr(fset, fd.Recv.List[0].Type), "*")
			if recv == "packageType" {
				continue
			}
			if strings.HasSuffix(recv, "Storage") {
				if !ast.IsExported(fd.Name.Name) {
					continue
				}
			} else if standard[fd.Name.Name] || !allowed[pkg][fd.Name.Name] {
				continue
			}
			var args []string
			if fd.Type.Params != nil {
				for _, p := range fd.Type.Params.List {
					n := len(p.Names)
					if n == 0 {
						n = 1
					}
					for j := 0; j < n; j++ {
						args = append(args, typeStr(fset, p.Type))
					}
				}
			}
			var rets []string
			if fd.Type.Results != nil {
				for _, r := range fd.Type.Results.List {
					n := len(r.Names)
					if n == 0 {
						n = 1
					}
					for j := 0; j < n; j++ {
						rets = append(rets, typeStr(fset, r.Type))
					}
				}
			}
			ret := ""
			switch len(rets) {
			case 1:
				ret = " " + rets[0]
			case 2:
				ret = " (" + strings.Join(rets, ", ") + ")"
			}
			sig := fmt.Sprintf("func (%s.%s) %s(%s)%s", pkg, recv, fd.Name.Name, strings.Join(args, ", "), ret)
			sig = strings.ReplaceAll(sig, "ecs.Seq[", "iter.Seq[")
			lines = append(lines, sig)
		}
		return nil
	})
	sort.Strings(lines)
	for _, l := range lines {
		fmt.Println(l)
	}
}
