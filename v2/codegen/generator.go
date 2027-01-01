package codegen

import (
	"errors"
	"fmt"
	"go/format"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"unicode"

	"github.com/aptos-labs/aptos-go-sdk/api"
)

// Options configures code generation behavior.
type Options struct {
	// PackageName is the Go package name for the generated code.
	// If empty, defaults to the module name.
	PackageName string

	// ModuleAddress overrides the module address in the generated code.
	// If empty, uses the address from the ABI.
	ModuleAddress string

	// GenerateStructs controls whether to generate Go structs from Move structs.
	// Default: true
	GenerateStructs bool

	// GenerateEntryFunctions controls whether to generate entry function wrappers.
	// Default: true
	GenerateEntryFunctions bool

	// GenerateViewFunctions controls whether to generate view function helpers.
	// Default: true
	GenerateViewFunctions bool

	// IncludePrivate includes private functions in generation (for testing).
	// Default: false
	IncludePrivate bool
}

// DefaultOptions returns options with sensible defaults.
func DefaultOptions() Options {
	return Options{
		GenerateStructs:        true,
		GenerateEntryFunctions: true,
		GenerateViewFunctions:  true,
		IncludePrivate:         false,
	}
}

// GeneratedCode represents the output of code generation.
type GeneratedCode struct {
	// PackageName is the Go package name.
	PackageName string

	// ModuleName is the Move module name.
	ModuleName string

	// Code is the formatted Go source code.
	Code []byte
}

// GenerateModule generates Go code from a Move module ABI.
func GenerateModule(module *api.MoveModule, opts Options) (*GeneratedCode, error) {
	if module == nil {
		return nil, errors.New("module ABI is nil")
	}

	// Apply defaults
	if opts.PackageName == "" {
		opts.PackageName = sanitizePackageName(module.Name)
	}
	if !opts.GenerateStructs && !opts.GenerateEntryFunctions && !opts.GenerateViewFunctions {
		opts = DefaultOptions()
		opts.PackageName = sanitizePackageName(module.Name)
	}

	// Build template data
	data := templateData{
		PackageName:   opts.PackageName,
		ModuleName:    module.Name,
		ModuleAddress: formatModuleAddress(module, opts),
		Structs:       make([]structData, 0),
		EntryFuncs:    make([]funcData, 0),
		ViewFuncs:     make([]funcData, 0),
	}

	// Generate structs
	if opts.GenerateStructs {
		for _, s := range module.Structs {
			if s.IsNative {
				continue // Skip native types
			}
			sd := convertStruct(s)
			data.Structs = append(data.Structs, sd)
		}
	}

	// Generate functions
	for _, f := range module.ExposedFunctions {
		if f.Visibility == api.MoveVisibilityPrivate && !opts.IncludePrivate {
			continue
		}

		fd := convertFunction(f, module.Name)

		if f.IsEntry && opts.GenerateEntryFunctions {
			data.EntryFuncs = append(data.EntryFuncs, fd)
		}
		if f.IsView && opts.GenerateViewFunctions {
			data.ViewFuncs = append(data.ViewFuncs, fd)
		}
	}

	makeNamesUnique(&data)

	// The helpers and imports depend on what the code uses
	code, err := executeTemplate(bodyTemplate, data)
	if err != nil {
		return nil, err
	}
	data.Body = code + usedHelpers(code)
	data.Imports = determineImports(data)

	// Execute template
	source, err := executeTemplate(moduleTemplate, data)
	if err != nil {
		return nil, err
	}
	// Format the generated code
	formatted, err := format.Source([]byte(source))
	if err != nil {
		// Return unformatted code for debugging
		return &GeneratedCode{
			PackageName: opts.PackageName,
			ModuleName:  module.Name,
			Code:        []byte(source),
		}, fmt.Errorf("formatting code: %w (unformatted code returned)", err)
	}

	return &GeneratedCode{
		PackageName: opts.PackageName,
		ModuleName:  module.Name,
		Code:        formatted,
	}, nil
}

func executeTemplate(text string, data templateData) (string, error) {
	tmpl, err := template.New("module").Funcs(templateFuncs).Parse(text)
	if err != nil {
		return "", fmt.Errorf("parsing template: %w", err)
	}
	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("executing template: %w", err)
	}
	return buf.String(), nil
}

// makeNamesUnique renames functions that have the same Go name as a struct or
// another function. In Move, e.g. Supply and supply don't conflict.
func makeNamesUnique(data *templateData) {
	used := map[string]bool{"ModuleAddress": true, "ModuleName": true}
	unique := func(name, suffix string) string {
		for used[name] {
			name += suffix
		}
		used[name] = true
		return name
	}
	for i := range data.Structs {
		s := &data.Structs[i]
		s.GoName = unique(s.GoName, "Struct")
		s.Comment = fmt.Sprintf("%s represents the Move struct %s", s.GoName, s.Name)
	}
	for i := range data.EntryFuncs {
		f := &data.EntryFuncs[i]
		f.GoName = unique(f.GoName, "Entry")
		f.Comment = fmt.Sprintf("%s creates an entry function payload for %s", f.GoName, f.MoveSignature)
	}
	for i := range data.ViewFuncs {
		f := &data.ViewFuncs[i]
		f.GoName = unique(f.GoName, "View")
		f.Comment = fmt.Sprintf("%s calls the view function %s", f.GoName, f.MoveSignature)
	}
}

// templateData holds all data needed for code generation.
type templateData struct {
	PackageName   string
	ModuleName    string
	ModuleAddress string
	Imports       []string
	Structs       []structData
	EntryFuncs    []funcData
	ViewFuncs     []funcData
	Body          string // The code after the package level declarations
}

type structData struct {
	Name          string
	GoName        string
	Fields        []fieldData
	GenericParams []string
	Abilities     []string
	Comment       string
}

type fieldData struct {
	Name    string
	GoName  string
	Type    string
	GoType  string
	Comment string
}

type funcData struct {
	Name           string
	GoName         string
	Params         []paramData
	Returns        []returnData
	GenericParams  []string
	IsEntry        bool
	IsView         bool
	Comment        string
	MoveSignature  string
	HasSigner      bool
	NonSignerCount int
}

type paramData struct {
	Name     string
	GoName   string
	Type     string
	GoType   string
	IsSigner bool
}

type returnData struct {
	Type   string
	GoType string
}

// sanitizePackageName converts a Move module name to a valid Go package name.
func sanitizePackageName(name string) string {
	// Convert to lowercase
	name = strings.ToLower(name)
	// Replace invalid characters with underscores
	var result strings.Builder
	foundLetter := false
	for _, r := range name {
		if unicode.IsLetter(r) {
			foundLetter = true
			result.WriteRune(r)
		} else if foundLetter && (unicode.IsDigit(r) || r == '_') {
			result.WriteRune(r)
		} else if foundLetter {
			result.WriteRune('_')
		}
		// Skip leading non-letter characters
	}
	if token.IsKeyword(result.String()) {
		result.WriteRune('_')
	}
	return result.String()
}

// formatModuleAddress formats the module address for code generation.
func formatModuleAddress(module *api.MoveModule, opts Options) string {
	if opts.ModuleAddress != "" {
		return opts.ModuleAddress
	}
	if module.Address != nil {
		return module.Address.String()
	}
	return "0x1"
}

// convertStruct converts a Move struct to Go struct data.
func convertStruct(s *api.MoveStruct) structData {
	sd := structData{
		Name:      s.Name,
		GoName:    toGoPublicName(s.Name),
		Abilities: make([]string, len(s.Abilities)),
		Comment:   fmt.Sprintf("%s represents the Move struct %s", toGoPublicName(s.Name), s.Name),
	}

	for i, a := range s.Abilities {
		sd.Abilities[i] = string(a)
	}

	for _, g := range s.GenericTypeParams {
		_ = g // Generic params are tracked but not fully implemented yet
		sd.GenericParams = append(sd.GenericParams, "T")
	}

	usedNames := make(map[string]bool)
	for _, f := range s.Fields {
		fd := fieldData{
			Name:   f.Name,
			GoName: toGoPublicName(f.Name),
			Type:   f.Type,
			GoType: moveTypeToGoType(f.Type),
		}
		if fd.GoName == "" || unicode.IsDigit(rune(fd.GoName[0])) {
			fd.GoName = "Field" + fd.GoName // Positional fields are called _0, _1, ...
		}
		// E.g. x and X are different fields in Move
		for usedNames[fd.GoName] {
			fd.GoName += "_"
		}
		usedNames[fd.GoName] = true
		sd.Fields = append(sd.Fields, fd)
	}

	return sd
}

// convertFunction converts a Move function to Go function data.
func convertFunction(f *api.MoveFunction, moduleName string) funcData {
	fd := funcData{
		Name:    f.Name,
		GoName:  toGoPublicName(f.Name),
		IsEntry: f.IsEntry,
		IsView:  f.IsView,
	}

	// Build Move signature for comment
	fd.MoveSignature = fmt.Sprintf("%s::%s(%s)", moduleName, f.Name, strings.Join(f.Params, ", "))

	// Convert generic type params
	for range f.GenericTypeParams {
		fd.GenericParams = append(fd.GenericParams, "T")
	}

	// Convert parameters
	paramIdx := 0
	for _, p := range f.Params {
		isSigner := p == "signer" || p == "&signer"
		if isSigner {
			fd.HasSigner = true
			continue // Signer is handled separately
		}

		pd := paramData{
			Name:     fmt.Sprintf("arg%d", paramIdx),
			GoName:   fmt.Sprintf("arg%d", paramIdx),
			Type:     p,
			GoType:   moveTypeToGoType(p),
			IsSigner: false,
		}
		fd.Params = append(fd.Params, pd)
		paramIdx++
	}
	fd.NonSignerCount = len(fd.Params)

	// Convert return types
	for _, r := range f.Return {
		rd := returnData{
			Type:   r,
			GoType: moveTypeToGoType(r),
		}
		fd.Returns = append(fd.Returns, rd)
	}

	// Generate comment
	if f.IsEntry {
		fd.Comment = fmt.Sprintf("%s creates an entry function payload for %s", fd.GoName, fd.MoveSignature)
	} else if f.IsView {
		fd.Comment = fmt.Sprintf("%s calls the view function %s", fd.GoName, fd.MoveSignature)
	}

	return fd
}

// moveTypeToGoType converts a Move type string to a Go type.
func moveTypeToGoType(moveType string) string {
	moveType = strings.TrimSpace(moveType)

	// Handle reference types
	if strings.HasPrefix(moveType, "&") {
		inner := strings.TrimPrefix(moveType, "&")
		inner = strings.TrimPrefix(inner, "mut ")
		return moveTypeToGoType(inner)
	}

	// Handle vector types
	if strings.HasPrefix(moveType, "vector<") && strings.HasSuffix(moveType, ">") {
		inner := moveType[7 : len(moveType)-1]
		if inner == "u8" {
			return "[]byte"
		}
		return "[]" + moveTypeToGoType(inner)
	}

	// Handle primitive types
	switch moveType {
	case "bool":
		return "bool"
	case "u8":
		return "uint8"
	case "u16":
		return "uint16"
	case "u32":
		return "uint32"
	case "u64":
		return "uint64"
	case "u128":
		return "*big.Int"
	case "u256", "i128", "i256":
		return "*big.Int"
	case "i8", "i16", "i32", "i64":
		return "int" + moveType[1:]
	case "address", "signer", "&signer":
		return "aptos.AccountAddress"
	}

	// Handle generic type parameters (T0, T1, etc.)
	if matched, _ := regexp.MatchString(`^T\d+$`, moveType); matched {
		return "any"
	}

	// Handle struct types (0x1::module::Struct or 0x1::module::Struct<...>)
	// Need to parse carefully to handle nested generics
	if strings.Contains(moveType, "::") {
		// Find the struct address::module::name portion (everything before first <)
		structPath := moveType
		genericPart := ""
		if bracketIdx := strings.Index(moveType, "<"); bracketIdx != -1 {
			structPath = moveType[:bracketIdx]
			genericPart = moveType[bracketIdx:]
		}

		// Split the path
		parts := strings.Split(structPath, "::")
		if len(parts) >= 3 {
			moduleName := parts[1]
			structName := parts[len(parts)-1]

			// Special cases for common types
			switch {
			case moduleName == "string" && structName == "String":
				return "string"
			case moduleName == "option" && structName == "Option":
				// Extract the inner type from Option<...>
				if genericPart != "" && strings.HasPrefix(genericPart, "<") && strings.HasSuffix(genericPart, ">") {
					innerType := genericPart[1 : len(genericPart)-1]
					return "*" + moveTypeToGoType(innerType)
				}
				return "*any"
			case moduleName == "object" && structName == "Object":
				// Objects are always addresses
				return "aptos.AccountAddress"
			case moduleName == "table" && structName == "Table":
				// Tables map to a generic map type
				return "any" // Tables need special handling
			case moduleName == "aggregator" && structName == "Aggregator":
				return "*big.Int"
			}

			// For structs from other modules, use 'any' since they won't be defined
			// in the generated package. The generated code should still compile.
			return "any"
		}
	}

	// Default to any for unknown types
	return "any"
}

// toGoPublicName converts a snake_case name to PascalCase.
func toGoPublicName(name string) string {
	parts := strings.Split(name, "_")
	var result strings.Builder
	for _, part := range parts {
		if len(part) > 0 {
			result.WriteString(strings.ToUpper(part[:1]))
			if len(part) > 1 {
				result.WriteString(part[1:])
			}
		}
	}
	return result.String()
}

// determineImports determines which imports are needed based on generated code.
func determineImports(data templateData) []string {
	var imports []string
	for _, path := range []string{"context", "encoding/hex", "errors", "fmt", "math/big", "strconv", "strings"} {
		name := path[strings.LastIndex(path, "/")+1:]
		if regexp.MustCompile(`\b` + name + `\.[A-Z]`).MatchString(data.Body) {
			imports = append(imports, strconv.Quote(path))
		}
	}
	return append(imports, "", `aptos "github.com/aptos-labs/aptos-go-sdk/v2"`)
}

// splitMoveType splits a Move type into the part before the type arguments, and
// its only type argument if there is one.
func splitMoveType(moveType string) (string, string) {
	moveType = strings.TrimSpace(moveType)
	moveType = strings.TrimPrefix(strings.TrimPrefix(moveType, "&"), "mut ")
	base, arg, ok := strings.Cut(moveType, "<")
	if !ok {
		return moveType, ""
	}
	return base, strings.TrimSuffix(arg, ">")
}

// isMoveOption tells if moveTypeToGoType treats this as an Option
func isMoveOption(base string) bool {
	parts := strings.Split(base, "::")
	return len(parts) >= 3 && parts[1] == "option" && parts[len(parts)-1] == "Option"
}

// toArg gives a Go expression that converts the expression value, which has the Go
// type of moveType, to an argument of a payload.
func toArg(moveType, value string) string {
	base, arg := splitMoveType(moveType)
	var inner string
	switch {
	case base == "u128" || base == "u256" || base == "i128" || base == "i256":
		return fmt.Sprintf("aptos.%sArg{Value: %s}", strings.ToUpper(base), value)
	case base == "vector" && arg != "u8":
		if toArg(arg, "v") == "v" {
			return value
		}
		inner = "vectorArg"
	case isMoveOption(base) && arg != "":
		inner = "optionArg"
	default:
		return value
	}
	return fmt.Sprintf("%s(%s, func(v %s) any { return %s })", inner, value, moveTypeToGoType(arg), toArg(arg, "v"))
}

// decoder gives a Go expression for a function that converts a value returned by
// a view function to the Go type of moveType.
func decoder(moveType string) string {
	goType := moveTypeToGoType(moveType)
	base, arg := splitMoveType(moveType)
	switch {
	case goType == "any":
		return "decodeAny"
	case base == "vector" && arg != "u8":
		return fmt.Sprintf("decodeVector(%s)", decoder(arg))
	case isMoveOption(base):
		return fmt.Sprintf("decodeOption(%s)", decoder(arg))
	}
	switch goType {
	case "bool", "string":
		return "decodeAs[" + goType + "]"
	case "uint8", "uint16", "uint32", "uint64":
		return "decodeUint[" + goType + "]"
	case "int8", "int16", "int32", "int64":
		return "decodeInt[" + goType + "]"
	case "*big.Int":
		return "decodeBigInt"
	case "aptos.AccountAddress":
		return "decodeAddress"
	case "[]byte":
		return "decodeBytes"
	default:
		return "decodeAny"
	}
}

// helpers are functions that are only added to the generated code if it uses them.
// A helper can use the ones after it.
var helpers = []struct{ name, code string }{
	{"vectorArg", `
// vectorArg converts the elements of a vector argument
func vectorArg[T any](values []T, convert func(T) any) []any {
	args := make([]any, len(values))
	for i, v := range values {
		args[i] = convert(v)
	}
	return args
}
`},
	{"optionArg", `
// optionArg converts an Option argument, nil is None
func optionArg[T any](value *T, convert func(T) any) *aptos.Option {
	if value == nil {
		return aptos.None()
	}
	return aptos.Some(convert(*value))
}
`},
	{"decodeVector", `
func decodeVector[T any](decode func(any) (T, error)) func(any) ([]T, error) {
	return func(value any) ([]T, error) {
		values, err := decodeAs[[]any](value)
		if err != nil {
			return nil, err
		}
		result := make([]T, len(values))
		for i, v := range values {
			if result[i], err = decode(v); err != nil {
				return nil, err
			}
		}
		return result, nil
	}
}
`},
	{"decodeOption", `
// decodeOption decodes an Option, None is nil
func decodeOption[T any](decode func(any) (T, error)) func(any) (*T, error) {
	return func(value any) (*T, error) {
		option, err := decodeAs[map[string]any](value)
		if err != nil {
			return nil, err
		}
		values, err := decodeAs[[]any](option["vec"])
		if err != nil || len(values) == 0 {
			return nil, err
		}
		result, err := decode(values[0])
		if err != nil {
			return nil, err
		}
		return &result, nil
	}
}
`},
	{"decodeUint", `
func decodeUint[T uint8 | uint16 | uint32 | uint64](value any) (T, error) {
	// Up to u32 are numbers, and the others strings
	n, err := strconv.ParseUint(fmt.Sprint(value), 10, 64)
	if number, ok := value.(float64); ok {
		n, err = strconv.ParseUint(strconv.FormatFloat(number, 'f', -1, 64), 10, 64)
	}
	if err != nil || uint64(T(n)) != n {
		return 0, fmt.Errorf("unexpected integer %v in the result", value)
	}
	return T(n), nil
}
`},
	{"decodeInt", `
func decodeInt[T int8 | int16 | int32 | int64](value any) (T, error) {
	// Small integers can be numbers, and the others are strings
	n, err := strconv.ParseInt(fmt.Sprint(value), 10, 64)
	if number, ok := value.(float64); ok {
		n, err = strconv.ParseInt(strconv.FormatFloat(number, 'f', -1, 64), 10, 64)
	}
	if err != nil || int64(T(n)) != n {
		return 0, fmt.Errorf("unexpected integer %v in the result", value)
	}
	return T(n), nil
}
`},
	{"decodeBigInt", `
func decodeBigInt(value any) (*big.Int, error) {
	s, err := decodeAs[string](value)
	if err != nil {
		return nil, err
	}
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return nil, fmt.Errorf("unexpected integer %q in the result", s)
	}
	return n, nil
}
`},
	{"decodeAddress", `
func decodeAddress(value any) (aptos.AccountAddress, error) {
	// An Object is a struct with its address
	if object, ok := value.(map[string]any); ok {
		value = object["inner"]
	}
	s, err := decodeAs[string](value)
	if err != nil {
		return aptos.AccountAddress{}, err
	}
	return aptos.ParseAddress(s)
}
`},
	{"decodeBytes", `
func decodeBytes(value any) ([]byte, error) {
	s, err := decodeAs[string](value)
	if err != nil {
		return nil, err
	}
	return hex.DecodeString(strings.TrimPrefix(s, "0x"))
}
`},
	{"decodeAs", `
func decodeAs[T any](value any) (T, error) {
	result, ok := value.(T)
	if !ok {
		return result, fmt.Errorf("unexpected type %T in the result", value)
	}
	return result, nil
}
`},
	{"decodeAny", `
func decodeAny(value any) (any, error) { return value, nil }
`},
}

// usedHelpers gives the code of the helpers that are used by code.
func usedHelpers(code string) string {
	var used strings.Builder
	for _, helper := range helpers {
		if regexp.MustCompile(`\b` + helper.name + `\b`).MatchString(code + used.String()) {
			used.WriteString(helper.code)
		}
	}
	return used.String()
}

var templateFuncs = template.FuncMap{
	"join":    strings.Join,
	"toArg":   toArg,
	"decoder": decoder,
}

const moduleTemplate = `// Code generated by aptosgen. DO NOT EDIT.
// Source: {{.ModuleName}} module at {{.ModuleAddress}}

package {{.PackageName}}

import (
{{- range .Imports}}
	{{.}}
{{- end}}
)

// ModuleAddress is the address where the {{.ModuleName}} module is deployed.
var ModuleAddress = mustParseAddress("{{.ModuleAddress}}")

// ModuleName is the name of the Move module.
const ModuleName = "{{.ModuleName}}"

func mustParseAddress(s string) aptos.AccountAddress {
	addr, err := aptos.ParseAddress(s)
	if err != nil {
		panic(err)
	}
	return addr
}
{{.Body}}`

const bodyTemplate = `
{{- range $s := .Structs}}

// {{$s.Comment}}
// Abilities: {{join $s.Abilities ", "}}
type {{$s.GoName}} struct {
{{- range $s.Fields}}
	{{.GoName}} {{.GoType}} ` + "`" + `json:"{{.Name}}"` + "`" + ` // {{.Type}}
{{- end}}
}
{{- end}}

{{- range $f := .EntryFuncs}}

// {{$f.Comment}}
func {{$f.GoName}}({{if $f.HasSigner}}sender aptos.TransactionSigner{{end}}{{if and $f.HasSigner $f.Params}}, {{end}}{{range $i, $p := $f.Params}}{{if $i}}, {{end}}{{$p.GoName}} {{$p.GoType}}{{end}}{{if $f.GenericParams}}{{if or $f.HasSigner $f.Params}}, {{end}}typeArgs ...aptos.TypeTag{{end}}) (*aptos.EntryFunctionPayload, error) {
	{{- if $f.GenericParams}}
	if len(typeArgs) != {{len $f.GenericParams}} {
		return nil, fmt.Errorf("expected {{len $f.GenericParams}} type arguments, got %d", len(typeArgs))
	}
	{{- end}}
	return &aptos.EntryFunctionPayload{
		Module:   aptos.ModuleID{Address: ModuleAddress, Name: ModuleName},
		Function: "{{$f.Name}}",
		TypeArgs: {{if $f.GenericParams}}typeArgs{{else}}[]aptos.TypeTag{}{{end}},
		Args:     []any{ {{- range $i, $p := $f.Params}}{{if $i}}, {{end}}{{toArg $p.Type $p.GoName}}{{end -}} },
	}, nil
}
{{- end}}

{{- range $f := .ViewFuncs}}

// {{$f.Comment}}
func {{$f.GoName}}(ctx context.Context, client aptos.Client{{- range $i, $p := $f.Params}}, {{$p.GoName}} {{$p.GoType}}{{end}}{{if $f.GenericParams}}, typeArgs ...aptos.TypeTag{{end}}) ({{range $i, $r := $f.Returns}}result{{$i}} {{$r.GoType}}, {{end}}err error) {
	{{- if $f.GenericParams}}
	if len(typeArgs) != {{len $f.GenericParams}} {
		err = fmt.Errorf("expected {{len $f.GenericParams}} type arguments, got %d", len(typeArgs))
		return
	}
	{{- end}}
	{{if $f.Returns}}result{{else}}_{{end}}, err {{if $f.Returns}}:{{end}}= client.View(ctx, &aptos.ViewPayload{
		Module:   aptos.ModuleID{Address: ModuleAddress, Name: ModuleName},
		Function: "{{$f.Name}}",
		TypeArgs: {{if $f.GenericParams}}typeArgs{{else}}[]aptos.TypeTag{}{{end}},
		Args:     []any{ {{- range $i, $p := $f.Params}}{{if $i}}, {{end}}{{toArg $p.Type $p.GoName}}{{end -}} },
	})
	{{- if $f.Returns}}
	if err != nil {
		return
	}
	if len(result) != {{len $f.Returns}} {
		err = fmt.Errorf("expected {{len $f.Returns}} results, got %d", len(result))
		return
	}
	{{- range $i, $r := $f.Returns}}
	if result{{$i}}, err = {{decoder $r.Type}}(result[{{$i}}]); err != nil {
		return
	}
	{{- end}}
	{{- end}}
	return
}
{{- end}}
`
