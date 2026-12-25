// Package newpointer flags a variable that exists only to have its address
// taken, which new(expr) replaces since Go 1.26:
//
//	email := "a@b.c"        // before
//	return User{Email: &email}
//
//	email := new("a@b.c")   // after
//	return User{Email: email}
//
//	return User{Email: new("a@b.c")} // or inline
//
// golangci-lint's modernize only catches pointer helper functions.
package newpointer

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// Analyzer reports variables that are never used other than as &v.
var Analyzer = &analysis.Analyzer{
	Name: "newpointer",
	Doc:  "flag a variable only ever used as &v; new(expr) makes the pointer directly",
	Run:  run,
}

// use is how a variable is mentioned after its definition.
type use struct {
	count int
	addrs []*ast.UnaryExpr // the mentions that are &v
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}
		uses := collectUses(pass.TypesInfo, file)
		repeats := collectRepeats(file)
		ast.Inspect(file, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok || assign.Tok != token.DEFINE || len(assign.Lhs) != len(assign.Rhs) {
				return true
			}
			for i, lhs := range assign.Lhs {
				check(pass, uses, repeats, lhs, assign.Rhs[i])
			}
			return true
		})
	}
	return nil, nil //nolint:nilnil // what analysis.Analyzer asks for when there is no result
}

func collectUses(info *types.Info, file *ast.File) map[types.Object]use {
	uses := map[types.Object]use{}
	addrs := map[*ast.Ident]*ast.UnaryExpr{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.UnaryExpr:
			if id, ok := ast.Unparen(n.X).(*ast.Ident); ok && n.Op == token.AND {
				addrs[id] = n
			}
		case *ast.Ident:
			if obj := info.Uses[n]; obj != nil {
				u := uses[obj]
				u.count++
				if addr := addrs[n]; addr != nil {
					u.addrs = append(u.addrs, addr)
				}
				uses[obj] = u
			}
		}
		return true
	})
	return uses
}

// collectRepeats finds the code that can run more than once: loops and closures.
func collectRepeats(file *ast.File) []ast.Node {
	var repeats []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.FuncLit:
			repeats = append(repeats, n)
		}
		return true
	})
	return repeats
}

// canInline says whether new(...) can go where the &v is. With several uses,
// or one in a loop or closure the variable is outside of, each would get its
// own pointer instead of sharing one.
func canInline(repeats []ast.Node, def *ast.Ident, addrs []*ast.UnaryExpr) bool {
	if len(addrs) != 1 {
		return false
	}
	for _, n := range repeats {
		inside := func(pos token.Pos) bool { return n.Pos() <= pos && pos < n.End() }
		if inside(addrs[0].Pos()) && !inside(def.Pos()) {
			return false
		}
	}
	return true
}

// message gives the ways to write it, with the real code when it's short.
func message(name string, value ast.Expr, inline bool) string {
	code := types.ExprString(value)
	if len(code) > 60 {
		code = "..."
	}
	msg := fmt.Sprintf("%[1]s is only used as &%[1]s: write %[1]s := new(%[2]s) and use %[1]s", name, code)
	if inline {
		msg += fmt.Sprintf(", or write new(%s) in place of &%s", code, name)
	}
	return msg
}

func check(pass *analysis.Pass, uses map[types.Object]use, repeats []ast.Node, lhs, value ast.Expr) {
	id, ok := lhs.(*ast.Ident)
	if !ok {
		return
	}
	// Defs has no object for a variable := only reassigns.
	obj := pass.TypesInfo.Defs[id]
	u := uses[obj]
	if obj == nil || u.count == 0 || u.count != len(u.addrs) {
		return
	}
	// &T{...} already does this without new.
	if _, isLiteral := ast.Unparen(value).(*ast.CompositeLit); isLiteral {
		return
	}
	// Making the pointer where the variable was defined always means the
	// same, also when a use is in a loop or a closure.
	edits := []analysis.TextEdit{
		{Pos: value.Pos(), End: value.Pos(), NewText: []byte("new(")},
		{Pos: value.End(), End: value.End(), NewText: []byte(")")},
	}
	for _, addr := range u.addrs {
		edits = append(edits, analysis.TextEdit{Pos: addr.Pos(), End: addr.End(), NewText: []byte(id.Name)})
	}
	pass.Report(analysis.Diagnostic{
		Pos:     id.Pos(),
		End:     value.End(),
		Message: message(id.Name, value, canInline(repeats, id, u.addrs)),
		SuggestedFixes: []analysis.SuggestedFix{{
			Message:   "Use new(...)",
			TextEdits: edits,
		}},
	})
}
