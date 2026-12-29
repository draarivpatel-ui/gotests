// Package goparse contains logic for parsing Go files. Specifically it parses
// source and test files into domain models for generating tests.
package goparser

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/ioutil"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ast/astutil"

	"github.com/cweill/gotests/internal/models"
)

// ErrEmptyFile is returned when attempting to parse an empty Go source file.
var ErrEmptyFile = errors.New("file is empty")

// Result represents a parsed Go file containing the header information and function signatures.
type Result struct {
	// The package name and imports of a Go file.
	Header *models.Header
	// All the functions and methods in a Go file.
	Funcs []*models.Function
	// Names of the types declared in the file's package.
	TypeNames map[string]bool
}

// Parser parses Go source files into domain models for test generation.
type Parser struct {
	// The importer to resolve packages from import paths.
	Importer types.Importer
}

// Parse parses a given Go file at srcPath, along any files that share the same
// package, into a domain model for generating tests.
func (p *Parser) Parse(srcPath string, files []models.Path) (*Result, error) {
	b, err := p.readFile(srcPath)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	f, err := p.parseFile(fset, srcPath)
	if err != nil {
		return nil, err
	}
	fs, err := p.parseFiles(fset, f, files)
	if err != nil {
		return nil, err
	}
	result := &Result{
		Header: &models.Header{
			Comments: parsePkgComment(f, f.Package),
			Package:  f.Name.String(),
			Imports:  parseImports(f.Imports),
			Code:     goCode(b, f),
		},
		Funcs:     p.parseFunctions(fset, f, fs, b),
		TypeNames: typeNames(append([]*ast.File{f}, fs...)),
	}
	if models.Path(srcPath).IsTestPath() {
		setImportGroups(fset, f.Imports, result.Header.Imports)
	}
	for _, v := range fs {
		result.Header.Imports = append(result.Header.Imports, parseImports(v.Imports)...)
	}
	return result, nil
}

func (p *Parser) readFile(srcPath string) ([]byte, error) {
	b, err := ioutil.ReadFile(srcPath)
	if err != nil {
		return nil, fmt.Errorf("ioutil.ReadFile: %v", err)
	}
	if len(b) == 0 {
		return nil, ErrEmptyFile
	}
	return b, nil
}

func (p *Parser) parseFile(fset *token.FileSet, srcPath string) (*ast.File, error) {
	f, err := parser.ParseFile(fset, srcPath, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("target parser.ParseFile(): %v", err)
	}
	return f, nil
}

func (p *Parser) parseFiles(fset *token.FileSet, f *ast.File, files []models.Path) ([]*ast.File, error) {
	pkg := f.Name.String()
	var fs []*ast.File
	for _, file := range files {
		ff, err := parser.ParseFile(fset, string(file), nil, 0)
		if err != nil {
			return nil, fmt.Errorf("other file parser.ParseFile: %v", err)
		}
		if name := ff.Name.String(); name != pkg {
			continue
		}
		fs = append(fs, ff)
	}
	return fs, nil
}

func (p *Parser) parseFunctions(fset *token.FileSet, f *ast.File, fs []*ast.File, src []byte) []*models.Function {
	pkg, ul, el := p.parseTypes(fset, fs)
	// Parse type declarations to extract type parameters
	typeDecls := p.parseTypeDecls(f, fs)
	var funcs []*models.Function
	for _, d := range f.Decls {
		fDecl, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		fn := parseFunc(fDecl, ul, el, typeDecls)
		markMethodConstraints(fn, pkg)
		fn.IsBenchmark = hasBenchmarkParameter(fn, f.Imports)
		// Extract function body source code for AI context
		if fDecl.Body != nil {
			fn.Body = extractFunctionBody(fset, fDecl, src)
		}
		funcs = append(funcs, fn)
	}
	return funcs
}

// hasBenchmarkParameter resolves the testing import in the function's own file.
// Imports from other files cannot determine the meaning of a local qualifier.
func hasBenchmarkParameter(fn *models.Function, imports []*ast.ImportSpec) bool {
	if len(fn.Parameters) == 0 || fn.Parameters[0].Type == nil {
		return false
	}
	for _, imp := range imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil || importPath != "testing" {
			continue
		}
		name := "testing"
		if imp.Name != nil {
			name = imp.Name.Name
		}
		switch name {
		case "_":
			continue
		case ".":
			return fn.Parameters[0].Type.String() == "*B"
		default:
			return fn.Parameters[0].Type.String() == "*"+name+".B"
		}
	}
	return false
}

// typeNames returns the names of the package-level types declared in files.
func typeNames(files []*ast.File) map[string]bool {
	names := make(map[string]bool)
	for _, file := range files {
		for _, d := range file.Decls {
			genDecl, ok := d.(*ast.GenDecl)
			if !ok || genDecl.Tok != token.TYPE {
				continue
			}
			for _, spec := range genDecl.Specs {
				names[spec.(*ast.TypeSpec).Name.Name] = true
			}
		}
	}
	return names
}

type typeDecl struct {
	typeParams []*models.TypeParam
	structType *ast.StructType
}

// parseTypeDecls extracts type parameters and struct declarations from generic
// type declarations. It returns a map from type name to its declaration.
func (p *Parser) parseTypeDecls(f *ast.File, fs []*ast.File) map[string]*typeDecl {
	typeDecls := make(map[string]*typeDecl)

	// Parse the main file and all related files
	allFiles := append([]*ast.File{f}, fs...)

	for _, file := range allFiles {
		for _, d := range file.Decls {
			genDecl, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}

			for _, spec := range genDecl.Specs {
				typeSpec, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}

				// Extract type parameters if present
				if typeSpec.TypeParams != nil {
					tps := parseTypeParams(typeSpec.TypeParams)
					if len(tps) > 0 {
						decl := &typeDecl{typeParams: tps}
						if st, ok := typeSpec.Type.(*ast.StructType); ok {
							decl.structType = st
						}
						typeDecls[typeSpec.Name.Name] = decl
					}
				}
			}
		}
	}

	return typeDecls
}

func (p *Parser) parseTypes(fset *token.FileSet, fs []*ast.File) (*types.Package, map[string]types.Type, map[*types.Struct]ast.Expr) {
	conf := &types.Config{
		Importer: p.Importer,
		// Adding a NO-OP error function ignores errors and performs best-effort
		// type checking. https://godoc.org/golang.org/x/tools/go/types#Config
		Error: func(error) {},
	}
	ti := &types.Info{
		Types: make(map[ast.Expr]types.TypeAndValue),
	}
	// Note: conf.Check can fail, but since Info is not required data, it's ok.
	pkg, _ := conf.Check("", fset, fs, ti)
	ul := make(map[string]types.Type)
	el := make(map[*types.Struct]ast.Expr)
	for e, t := range ti.Types {
		// Collect the underlying types.
		ul[t.Type.String()] = t.Type.Underlying()
		// Collect structs to determine the fields of a receiver.
		if v, ok := t.Type.(*types.Struct); ok {
			el[v] = e
		}
	}
	return pkg, ul, el
}

// markMethodConstraints sets NeedsMethod on the type parameters of fn whose
// constraint requires a method, including through a named interface.
func markMethodConstraints(fn *models.Function, pkg *types.Package) {
	name := fn.Name
	if fn.Receiver != nil {
		name = extractBaseTypeName(fn.Receiver.Type.Value)
	}
	var tps *types.TypeParamList
	switch obj := pkg.Scope().Lookup(name).(type) {
	case *types.Func:
		tps = obj.Type().(*types.Signature).TypeParams()
	case *types.TypeName:
		if named, ok := obj.Type().(*types.Named); ok {
			tps = named.TypeParams()
		}
	}
	if tps.Len() != len(fn.TypeParams) {
		return
	}
	for i, tp := range fn.TypeParams {
		if iface, ok := tps.At(i).Constraint().Underlying().(*types.Interface); ok {
			tp.NeedsMethod = iface.NumMethods() > 0
		}
	}
}

// extractFunctionBody extracts the source code of a function body including the braces.
func extractFunctionBody(fset *token.FileSet, fDecl *ast.FuncDecl, src []byte) string {
	if fDecl.Body == nil {
		return ""
	}
	start := fset.Position(fDecl.Body.Lbrace).Offset
	end := fset.Position(fDecl.Body.Rbrace).Offset + 1 // Include the closing brace
	if start >= 0 && end <= len(src) && start < end {
		return string(src[start:end])
	}
	return ""
}

func parsePkgComment(f *ast.File, pkgPos token.Pos) []string {
	var comments []string
	var count int

	for _, comment := range f.Comments {

		if comment.End() >= pkgPos {
			break
		}
		for _, c := range comment.List {
			count += len(c.Text) + 1 // +1 for '\n'
			if count < int(c.End()) {
				n := int(c.End()) - count - 1
				comments = append(comments, strings.Repeat("\n", n))
				count++ // for last of '\n'
			}
			comments = append(comments, c.Text)
		}
	}

	if int(pkgPos)-count > 1 {
		comments = append(comments, strings.Repeat("\n", int(pkgPos)-count-2))
	}
	return comments
}

// Returns the Go code below the imports block.
func goCode(b []byte, f *ast.File) []byte {
	furthestPos := f.Name.End()
	for _, node := range f.Imports {
		if pos := node.End(); pos > furthestPos {
			furthestPos = pos
		}
	}
	if furthestPos < token.Pos(len(b)) {
		furthestPos++

		// Avoid wrong output on windows-encoded files
		if b[furthestPos-2] == '\r' && b[furthestPos-1] == '\n' && furthestPos < token.Pos(len(b)) {
			furthestPos++
		}
	}
	return b[furthestPos:]
}

func parseFunc(fDecl *ast.FuncDecl, ul map[string]types.Type, el map[*types.Struct]ast.Expr, typeDecls map[string]*typeDecl) *models.Function {
	f := &models.Function{
		Name:       fDecl.Name.String(),
		IsExported: fDecl.Name.IsExported(),
		Receiver:   parseReceiver(fDecl.Recv, ul, el),
		Parameters: parseFieldList(fDecl.Type.Params, ul),
		TypeParams: parseTypeParams(fDecl.Type.TypeParams),
	}

	// For methods on generic types, extract type parameters from the receiver type
	if f.Receiver != nil && f.Receiver.Type != nil {
		// Extract the base type name from receiver type (e.g., "Set" from "*Set[T]" or "Set[T]")
		typeName := extractBaseTypeName(f.Receiver.Type.Value)
		if decl, ok := typeDecls[typeName]; ok {
			// Use the type's type parameters under the names the receiver gives them.
			tps := decl.typeParams
			f.TypeParams = tps
			if names, blank := receiverTypeParamNames(fDecl, tps); names != nil {
				mapping := typeParamMapping(tps, names)
				f.TypeParams = renameTypeParams(tps, names)
				if len(f.Receiver.Fields) == 0 && decl.structType != nil {
					f.Receiver.Fields = parseFieldList(decl.structType.Fields, ul)
					renameFieldTypeParams(f.Receiver.Fields, mapping)
					nameReceiverFields(f.Receiver, ul)
				}
				if blank {
					f.Receiver.Type.Value = typeName + "[" + strings.Join(names, ", ") + "]"
				}
			}
		}
	}

	fs := parseFieldList(fDecl.Type.Results, ul)
	i := 0
	for _, fi := range fs {
		if fi.Type.String() == "error" {
			f.ReturnsError = true
			continue
		}
		fi.Index = i
		f.Results = append(f.Results, fi)
		i++
	}
	return f
}

// receiverTypeParamNames returns the names a method receiver gives to the
// type parameters of its type. A blank name is replaced by a name the method
// does not use, because it must still be instantiated in the generated test.
// Nil means the receiver does not name every type parameter. The result is
// true when the receiver had a blank name.
func receiverTypeParamNames(fDecl *ast.FuncDecl, tps []*models.TypeParam) ([]string, bool) {
	expr := fDecl.Recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	var args []ast.Expr
	switch v := expr.(type) {
	case *ast.IndexExpr:
		args = []ast.Expr{v.Index}
	case *ast.IndexListExpr:
		args = v.Indices
	}
	if len(args) != len(tps) {
		return nil, false
	}

	used := make(map[string]bool)
	ast.Inspect(fDecl.Type, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			used[id.Name] = true
		}
		return true
	})
	names := make([]string, len(args))
	for i, arg := range args {
		id, ok := arg.(*ast.Ident)
		if !ok {
			return nil, false
		}
		names[i] = id.Name
		used[id.Name] = true
	}
	blank := false
	for i, name := range names {
		if name != "_" {
			continue
		}
		blank = true
		name = tps[i].Name
		for used[name] {
			name += "_"
		}
		names[i] = name
		used[name] = true
	}
	return names, blank
}

func typeParamMapping(tps []*models.TypeParam, names []string) map[string]string {
	mapping := make(map[string]string, len(tps))
	for i, tp := range tps {
		mapping[tp.Name] = names[i]
	}
	return mapping
}

// renameTypeParams returns a copy of tps with the given names, also renamed in
// constraints that refer to other type parameters.
func renameTypeParams(tps []*models.TypeParam, names []string) []*models.TypeParam {
	mapping := typeParamMapping(tps, names)
	renamed := make([]*models.TypeParam, len(tps))
	for i, tp := range tps {
		renamed[i] = &models.TypeParam{
			Name:       names[i],
			Constraint: renameIdents(tp.Constraint, mapping),
		}
	}
	return renamed
}

// renameFieldTypeParams renames type parameters in struct field types. Fields
// declared together share one Expression, so each is renamed only once.
func renameFieldTypeParams(fields []*models.Field, mapping map[string]string) {
	done := make(map[*models.Expression]bool)
	for _, field := range fields {
		if field.Type != nil && !done[field.Type] {
			done[field.Type] = true
			field.Type.Value = renameIdents(field.Type.Value, mapping)
		}
	}
}

// nameReceiverFields fills embedded field names from the type checker's struct.
func nameReceiverFields(receiver *models.Receiver, ul map[string]types.Type) {
	t, ok := ul[receiver.Type.Value]
	if !ok {
		return
	}
	st, ok := t.(*types.Struct)
	if !ok {
		return
	}
	for i, field := range receiver.Fields {
		if i >= st.NumFields() {
			break
		}
		field.Name = st.Field(i).Name()
	}
}

// renameIdents renames type names in an expression. Selectors such as pkg.T
// and the names of methods, fields and parameters are left alone.
func renameIdents(expr string, mapping map[string]string) string {
	e, err := parser.ParseExpr(expr)
	if err != nil {
		return expr
	}
	astutil.Apply(e, func(c *astutil.Cursor) bool {
		switch n := c.Node().(type) {
		case *ast.SelectorExpr:
			return false
		case *ast.Ident:
			if _, ok := c.Parent().(*ast.Field); ok && c.Name() == "Names" {
				return true
			}
			if name, ok := mapping[n.Name]; ok {
				n.Name = name
			}
		}
		return true
	}, nil)
	return types.ExprString(e)
}

// extractBaseTypeName extracts the base type name from a receiver type string
// Examples: "*Set[T]" -> "Set", "Set[T]" -> "Set", "Map[K,V]" -> "Map", "*Foo" -> "Foo"
func extractBaseTypeName(typeStr string) string {
	// Remove pointer prefix
	typeStr = strings.TrimPrefix(typeStr, "*")
	// Find the opening bracket for type parameters
	if idx := strings.Index(typeStr, "["); idx != -1 {
		return typeStr[:idx]
	}
	return typeStr
}

func parseImports(imps []*ast.ImportSpec) []*models.Import {
	var is []*models.Import
	for _, imp := range imps {
		var n string
		if imp.Name != nil {
			n = imp.Name.String()
		}
		is = append(is, &models.Import{
			Name: n,
			Path: imp.Path.Value,
		})
	}
	return is
}

// setImportGroups numbers the groups of imports separated by blank lines.
func setImportGroups(fset *token.FileSet, specs []*ast.ImportSpec, imps []*models.Import) {
	group, prevLine := 0, 0
	for i, spec := range specs {
		start := spec.Pos()
		if spec.Doc != nil {
			start = spec.Doc.Pos()
		}
		if i == 0 || fset.Position(start).Line > prevLine+1 {
			group++
		}
		imps[i].Group = group
		end := spec.End()
		if spec.Comment != nil {
			end = spec.Comment.End()
		}
		prevLine = fset.Position(end).Line
	}
}

func parseReceiver(fl *ast.FieldList, ul map[string]types.Type, el map[*types.Struct]ast.Expr) *models.Receiver {
	if fl == nil {
		return nil
	}
	r := &models.Receiver{
		Field: parseFieldList(fl, ul)[0],
	}
	t, ok := ul[r.Type.Value]
	if !ok {
		return r
	}
	s, ok := t.(*types.Struct)
	if !ok {
		return r
	}
	st, found := el[s]
	if !found {
		return r
	}
	r.Fields = append(r.Fields, parseFieldList(st.(*ast.StructType).Fields, ul)...)
	for i, f := range r.Fields {
		// https://github.com/cweill/gotests/issues/69
		if i >= s.NumFields() {
			break
		}
		f.Name = s.Field(i).Name()
	}
	return r

}

func parseFieldList(fl *ast.FieldList, ul map[string]types.Type) []*models.Field {
	if fl == nil {
		return nil
	}
	i := 0
	var fs []*models.Field
	for _, f := range fl.List {
		for _, pf := range parseFields(f, ul) {
			pf.Index = i
			fs = append(fs, pf)
			i++
		}
	}
	return fs
}

func parseFields(f *ast.Field, ul map[string]types.Type) []*models.Field {
	t := parseExpr(f.Type, ul)
	if len(f.Names) == 0 {
		return []*models.Field{{
			Type: t,
		}}
	}
	var fs []*models.Field
	for _, n := range f.Names {
		fs = append(fs, &models.Field{
			Name: n.Name,
			Type: t,
		})
	}
	return fs
}

func parseExpr(e ast.Expr, ul map[string]types.Type) *models.Expression {
	switch v := e.(type) {
	case *ast.StarExpr:
		val := types.ExprString(v.X)
		return &models.Expression{
			Value:      val,
			IsStar:     true,
			Underlying: underlying(val, ul),
		}
	case *ast.Ellipsis:
		exp := parseExpr(v.Elt, ul)
		return &models.Expression{
			Value:      exp.Value,
			IsStar:     exp.IsStar,
			IsVariadic: true,
			Underlying: underlying(exp.Value, ul),
		}
	default:
		val := types.ExprString(e)
		return &models.Expression{
			Value:      val,
			Underlying: underlying(val, ul),
			IsWriter:   val == "io.Writer",
		}
	}
}

func underlying(val string, ul map[string]types.Type) string {
	if ul[val] != nil {
		return ul[val].String()
	}
	return ""
}

func parseTypeParams(fl *ast.FieldList) []*models.TypeParam {
	if fl == nil {
		return nil
	}
	var tps []*models.TypeParam
	for _, f := range fl.List {
		// Extract constraint as string
		constraint := types.ExprString(f.Type)
		// Each field can have multiple names (e.g., T, U any)
		for _, name := range f.Names {
			tps = append(tps, &models.TypeParam{
				Name:       name.Name,
				Constraint: constraint,
			})
		}
	}
	return tps
}
