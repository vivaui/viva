// Command appaudit points at the patterns that keep a Viva application busy
// when it has nothing to do, or stall its window thread. It reads Go source
// without building it, so a finding is a place to look, not a verdict:
//
//   - ticker: time.NewTicker or time.Tick. A ticker wakes the process on a
//     schedule whether or not anything changed. Wait for the event that says
//     something did (a file or network notification, a channel, Post), or ask
//     for one timer when work becomes due.
//   - paint-io: a file-system call in a function that is handed a canvas, a
//     page function or a draw context. Paint and declaration run on the window
//     thread every frame; a slow or locked disk stalls the window.
//   - frame-loop: canvas.RequestFrameIn with a duration of a frame or less,
//     outside any condition. It asks for frames forever.
//
// A line that does this on purpose says why with a directive on it or on the
// line above, and is not reported:
//
//	ticker := time.NewTicker(interval) //appaudit:allow keepalive the protocol requires
//
// Test files, vendor, testdata and third_party are skipped. Run it with the
// packages to read, ./... for a tree:
//
//	go run github.com/vivaui/viva/tools/appaudit ./...
//
// It exits 1 when it reports anything and 2 when it cannot read the source.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const directive = "//appaudit:allow"

type finding struct {
	position token.Position
	check    string
	message  string
}

func (f finding) String() string {
	return fmt.Sprintf("%s:%d: %s: %s", f.position.Filename, f.position.Line, f.check, f.message)
}

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: appaudit [packages]   (./... reads a tree)")
	}
	flag.Parse()
	patterns := flag.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	files, err := sourceFiles(patterns)
	if err != nil {
		fmt.Fprintln(os.Stderr, "appaudit:", err)
		os.Exit(2)
	}
	var findings []finding
	fset := token.NewFileSet()
	for _, path := range files {
		found, err := auditFile(fset, path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "appaudit:", err)
			os.Exit(2)
		}
		findings = append(findings, found...)
	}
	for _, f := range findings {
		fmt.Println(f)
	}
	if len(findings) > 0 {
		fmt.Fprintf(os.Stderr, "appaudit: %d finding(s); fix them, or say why on the line with %s <reason>\n", len(findings), directive)
		os.Exit(1)
	}
}

// sourceFiles lists the non-test Go files the patterns name, in order.
func sourceFiles(patterns []string) ([]string, error) {
	var files []string
	for _, pattern := range patterns {
		root, recursive := strings.CutSuffix(pattern, "/...")
		if root == "." || root == "" {
			root = "."
		}
		info, err := os.Stat(root)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			files = append(files, root)
			continue
		}
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if path != root && (!recursive || skippedDir(entry.Name())) {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	return files, nil
}

func skippedDir(name string) bool {
	return name == "vendor" || name == "testdata" || name == "third_party" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// auditFile reports what one file does.
func auditFile(fset *token.FileSet, path string) ([]finding, error) {
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	allowed := allowedLines(fset, file)
	var findings []finding
	report := func(node ast.Node, check, message string) {
		position := fset.Position(node.Pos())
		if allowed[position.Line] {
			return
		}
		findings = append(findings, finding{position: position, check: check, message: message})
	}
	timePkg, osPkg, uiPkg := importName(file, "time"), importName(file, "os"), importName(file, "github.com/vivaui/viva/ui")

	// stack is the path from the file to the node being visited, which says
	// what function a call is in and whether a condition guards it.
	var stack []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, node)
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if pkg, name, ok := qualified(call.Fun); ok {
			switch {
			case pkg == timePkg && (name == "NewTicker" || name == "Tick"):
				report(call, "ticker", "time."+name+" wakes the process on a schedule; wait for an event, or ask for one timer when work is due")
			case pkg == osPkg && fileCalls[name] && paintsFrame(stack, uiPkg):
				report(call, "paint-io", "os."+name+" in a function that paints or declares the page runs on the window thread every frame")
			}
		}
		if selector, ok := call.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "RequestFrameIn" && len(call.Args) == 1 {
			if wait, ok := duration(call.Args[0], timePkg); ok && wait <= frame && !conditional(stack) {
				report(call, "frame-loop", "RequestFrameIn of a frame or less, outside any condition, asks for frames forever")
			}
		}
		return true
	})
	return findings, nil
}

var fileCalls = map[string]bool{
	"Open": true, "OpenFile": true, "Create": true, "ReadFile": true, "WriteFile": true, "ReadDir": true,
	"Stat": true, "Lstat": true, "Rename": true, "Remove": true, "RemoveAll": true, "Mkdir": true, "MkdirAll": true,
}

// allowedLines are the lines a directive covers: its own, and the next one when
// it stands alone.
func allowedLines(fset *token.FileSet, file *ast.File) map[int]bool {
	allowed := map[int]bool{}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			reason, ok := strings.CutPrefix(comment.Text, directive)
			if !ok || strings.TrimSpace(reason) == "" {
				continue
			}
			line := fset.Position(comment.Pos()).Line
			allowed[line] = true
			allowed[line+1] = true
		}
	}
	return allowed
}

// importName is the name a file refers to an import path by, "" when it does
// not import it.
func importName(file *ast.File, path string) string {
	for _, spec := range file.Imports {
		if value, _ := strconv.Unquote(spec.Path.Value); value != path {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return path[strings.LastIndexByte(path, '/')+1:]
	}
	return ""
}

func qualified(expr ast.Expr) (pkg, name string, ok bool) {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", "", false
	}
	ident, ok := selector.X.(*ast.Ident)
	if !ok {
		return "", "", false
	}
	return ident.Name, selector.Sel.Name, true
}

// paintsFrame reports whether the innermost function on the stack is handed a
// canvas or a draw context, or declares the page's elements: a page function
// takes no argument of its own, so it is known by the elements it declares.
func paintsFrame(stack []ast.Node, uiPkg string) bool {
	for index := len(stack) - 1; index >= 0; index-- {
		switch fn := stack[index].(type) {
		case *ast.FuncDecl:
			if declaresPage(fn.Body, uiPkg) {
				return true
			}
			return handedFrame(fn.Type.Params)
		case *ast.FuncLit:
			return handedFrame(fn.Type.Params)
		}
	}
	return false
}

func handedFrame(params *ast.FieldList) bool {
	if params == nil {
		return false
	}
	for _, field := range params.List {
		if frameType(field.Type) {
			return true
		}
	}
	return false
}

// declaresPage reports whether a function declares the page's elements, which a
// page function does and a piece of background work does not.
func declaresPage(body *ast.BlockStmt, uiPkg string) bool {
	if body == nil || uiPkg == "" {
		return false
	}
	declares := false
	ast.Inspect(body, func(n ast.Node) bool {
		if declares {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			if pkg, _, ok := qualified(call.Fun); ok && pkg == uiPkg {
				declares = true
			}
		}
		return !declares
	})
	return declares
}

func frameType(expr ast.Expr) bool {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	pkg, name, ok := qualified(expr)
	if !ok {
		return false
	}
	return pkg == "gfx" && name == "Canvas" || pkg == "ui" && (name == "C" || name == "DrawContext")
}

// conditional reports whether the node is inside an if, switch, select or a
// loop of the innermost function, or comes after an if of that function that
// returns: the guard Go writes as an early return.
func conditional(stack []ast.Node) bool {
	for index := len(stack) - 2; index >= 0; index-- {
		switch fn := stack[index].(type) {
		case *ast.IfStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.CaseClause, *ast.CommClause, *ast.ForStmt, *ast.RangeStmt:
			return true
		case *ast.FuncDecl:
			return guardedEarlier(fn.Body, stack[index+1:])
		case *ast.FuncLit:
			return guardedEarlier(fn.Body, stack[index+1:])
		}
	}
	return false
}

// guardedEarlier reports whether a statement of body before the one leading to
// the node is an if whose branch returns.
func guardedEarlier(body *ast.BlockStmt, path []ast.Node) bool {
	if body == nil || len(path) < 2 {
		return false
	}
	current := path[1] // path[0] is the body itself
	for _, statement := range body.List {
		if ast.Node(statement) == current {
			return false
		}
		guard, ok := statement.(*ast.IfStmt)
		if !ok || len(guard.Body.List) == 0 {
			continue
		}
		if _, returns := guard.Body.List[len(guard.Body.List)-1].(*ast.ReturnStmt); returns {
			return true
		}
	}
	return false
}

// frame is the longest wait that still counts as asking for the next frame.
const frame = 33

// duration evaluates a constant wait written with the time package, in
// milliseconds: 16*time.Millisecond, time.Second/60, a bare time.Millisecond.
func duration(expr ast.Expr, timePkg string) (float64, bool) {
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return duration(e.X, timePkg)
	case *ast.SelectorExpr:
		if pkg, name, ok := qualified(e); ok && pkg == timePkg {
			unit, known := units[name]
			return unit, known
		}
	case *ast.BinaryExpr:
		left, leftUnit := duration(e.X, timePkg)
		right, rightUnit := duration(e.Y, timePkg)
		leftNumber, leftOK := number(e.X)
		rightNumber, rightOK := number(e.Y)
		switch {
		case e.Op == token.MUL && leftUnit && rightOK:
			return left * rightNumber, true
		case e.Op == token.MUL && leftOK && rightUnit:
			return leftNumber * right, true
		case e.Op == token.QUO && leftUnit && rightOK && rightNumber != 0:
			return left / rightNumber, true
		}
	}
	return 0, false
}

func number(expr ast.Expr) (float64, bool) {
	if paren, ok := expr.(*ast.ParenExpr); ok {
		return number(paren.X)
	}
	literal, ok := expr.(*ast.BasicLit)
	if !ok || (literal.Kind != token.INT && literal.Kind != token.FLOAT) {
		return 0, false
	}
	value, err := strconv.ParseFloat(literal.Value, 64)
	return value, err == nil
}

var units = map[string]float64{
	"Nanosecond": 1e-6, "Microsecond": 1e-3, "Millisecond": 1, "Second": 1000, "Minute": 60000, "Hour": 3600000,
}
