package main

import (
	"fmt"
	"go/ast"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseBindDirectives_RejectsUnknownKey(t *testing.T) {
	doc := &ast.CommentGroup{List: []*ast.Comment{{Text: "//jjui:bind scope=revisions.squash action=apply nope=x"}}}
	parsed := parseBindDirectives(doc, "Apply")
	require.Len(t, parsed, 1)
	require.NotEmpty(t, parsed[0].Errs)
}

func TestParseBindDirectives_ParsesQuotedActionCondition(t *testing.T) {
	doc := &ast.CommentGroup{List: []*ast.Comment{{Text: `//jjui:bind scope=revisions action=diff when="revisions.has_revision && !revisions.is_empty"`}}}
	parsed := parseBindDirectives(doc, "ShowDiff")
	require.Len(t, parsed, 1)
	require.Empty(t, parsed[0].Errs)
	require.Equal(t, "revisions.has_revision && !revisions.is_empty", parsed[0].Rule.When)
}

func TestValidateRules_RejectsTypeMismatch(t *testing.T) {
	rules := []bindRule{{
		Scope:  "revisions.squash",
		Action: "apply",
		Intent: "Apply",
		Set:    map[string]string{"Force": "1"},
	}}
	intents := map[string]intentTypeMeta{"Apply": {Fields: map[string]string{"Force": "bool"}}}
	err := validateRules(rules, intents, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "expected bool")
}

func TestValidateRules_RejectsInvalidScopeFormat(t *testing.T) {
	rules := []bindRule{{Scope: "ui..global", Action: "apply", Intent: "Apply"}}
	intents := map[string]intentTypeMeta{"Apply": {Fields: map[string]string{}}}
	err := validateRules(rules, intents, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid scope")
}

func TestValidateRules_RejectsInvalidActionFormat(t *testing.T) {
	rules := []bindRule{{Scope: "ui", Action: "set.target", Intent: "Apply"}}
	intents := map[string]intentTypeMeta{"Apply": {Fields: map[string]string{}}}
	err := validateRules(rules, intents, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid action")
}

func TestValidateRules_RejectsDuplicateFullActionID(t *testing.T) {
	rules := []bindRule{
		{Scope: "ui", Action: "apply", Intent: "Apply"},
		{Scope: "ui", Action: "apply", Intent: "Apply"},
	}
	intents := map[string]intentTypeMeta{"Apply": {Fields: map[string]string{}}}
	err := validateRules(rules, intents, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "duplicate full action id")
}

func TestValidateActionMetadata_RejectsMissingScopes(t *testing.T) {
	err := validateActionMetadata([]string{"apply", ""}, map[string][]string{"apply": {"ui"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "has no scopes")
}

func TestDeriveActionConditions(t *testing.T) {
	rules := []bindRule{
		{Scope: "revisions", Action: "diff", When: "revisions.has_revision&&!revisions.is_empty"},
		{Scope: "revisions", Action: "split", When: "revisions.has_revision&&!revisions.is_empty"},
		{Scope: "revisions", Action: "split_parallel", When: "revisions.has_revision&&!revisions.is_empty"},
	}
	conditions, err := deriveActionConditions(rules)
	require.NoError(t, err)
	require.Equal(t, "revisions.has_revision&&!revisions.is_empty", conditions["revisions.diff"])

	rules = append(rules, bindRule{Scope: "revisions", Action: "diff", When: "false"})
	_, err = deriveActionConditions(rules)
	require.Error(t, err)
	require.Contains(t, err.Error(), "conflicting when conditions")
}

func TestGeneratedCatalogIsUpToDate(t *testing.T) {
	root := repoRoot(t)

	intents, err := collectIntentTypeMeta(filepath.Join(root, "internal/ui/intents"))
	require.NoError(t, err)

	rules, err := collectBindRules(filepath.Join(root, "internal/ui/intents"))
	require.NoError(t, err)
	enums, err := collectEnumTypeMeta(filepath.Join(root, "internal/ui/intents"))
	require.NoError(t, err)

	err = validateRules(rules, intents, enums)
	require.NoError(t, err)
	actionIDs := deriveActionIDs(rules)

	generated, err := generateCatalogSource(rules, intents, enums)
	require.NoError(t, err)

	current, err := os.ReadFile(filepath.Join(root, "internal/ui/actions/catalog_gen.go"))
	require.NoError(t, err)

	require.Equal(t, string(current), string(generated), "generated catalog is stale; run `go run ./cmd/genactions`")

	schemas, requiredArgs, err := deriveActionArgSchemas(rules, intents, enums)
	require.NoError(t, err)
	scopes := deriveActionScopes(rules)
	err = validateActionMetadata(actionIDs, scopes)
	require.NoError(t, err)
	conditions, err := deriveActionConditions(rules)
	require.NoError(t, err)
	metaGenerated, err := generateActionMetaSource(schemas, requiredArgs, scopes, conditions, deriveCancelActions(rules))
	require.NoError(t, err)
	metaCurrent, err := os.ReadFile(filepath.Join(root, "internal/ui/actionmeta/builtins_gen.go"))
	require.NoError(t, err)
	require.Equal(t, string(metaCurrent), string(metaGenerated), "generated action meta is stale; run `go run ./cmd/genactions`")
}

func TestGeneratedLuaTypesIsUpToDate(t *testing.T) {
	root := repoRoot(t)

	intents, err := collectIntentTypeMeta(filepath.Join(root, "internal/ui/intents"))
	require.NoError(t, err)

	rules, err := collectBindRules(filepath.Join(root, "internal/ui/intents"))
	require.NoError(t, err)
	enums, err := collectEnumTypeMeta(filepath.Join(root, "internal/ui/intents"))
	require.NoError(t, err)

	err = validateRules(rules, intents, enums)
	require.NoError(t, err)
	actionIDs := deriveActionIDs(rules)

	schemas, requiredArgs, err := deriveActionArgSchemas(rules, intents, enums)
	require.NoError(t, err)

	generated, err := generateLuaTypesSource(actionIDs, schemas, requiredArgs)
	require.NoError(t, err)

	current, err := os.ReadFile(filepath.Join(root, "internal/config/default/types.lua"))
	require.NoError(t, err)
	require.Equal(t, string(current), string(generated), "generated types.lua is stale; run `go run ./cmd/genactions`")
}

func TestGeneratedLuaTypes_HandWrittenFunctionsMatchRootFields(t *testing.T) {
	generated, err := generateLuaTypesSource(nil, nil, nil)
	require.NoError(t, err)

	content := string(generated)
	for _, fn := range luaHandWrittenFunctions {
		require.Contains(t, content, fn.Declaration)
		require.Contains(t, content, fmt.Sprintf("---@field %s %s", fn.FieldName, fn.FieldType))
	}
}

func TestGeneratedLuaTypes_DocumentsInputValueAndChangeWorkspace(t *testing.T) {
	generated, err := generateLuaTypesSource(nil, nil, nil)
	require.NoError(t, err)

	content := string(generated)
	require.Contains(t, content, "---@param options? {title?: string, prompt?: string, value?: string} Input options")
	require.Contains(t, content, "function change_workspace(path) end")
	require.Contains(t, content, "---@field change_workspace fun(path: string): boolean?, string?")
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func TestStringsArg(t *testing.T) {
	require.NoError(t, validateSetValueType("[]string", "$strings(options)", nil))
	err := validateSetValueType("[]string", `"ci.skip"`, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "expected $strings")

	name, typ, required, ok := parseArgRef("[]string", "$strings(options)", nil)
	require.True(t, ok)
	require.Equal(t, "options", name)
	require.Equal(t, "strings", typ)
	require.False(t, required)

	require.Equal(t, `actionargs.StringsArg(args, "options")`, renderValue("[]string", "$strings(options)", nil))
	require.True(t, rulesUseActionArgs([]bindRule{{Set: map[string]string{"Options": "$strings(options)"}}}))
	require.Equal(t, "string[]", schemaTypeToLua("strings"))
	require.Equal(t, "[]string", exprTypeName(&ast.ArrayType{Elt: ast.NewIdent("string")}))

	src, err := generateActionMetaSource(map[string]map[string]string{"ui.push": {"options": "strings"}}, nil, map[string][]string{"ui.push": {"ui"}}, nil, nil)
	require.NoError(t, err)
	require.Contains(t, string(src), `case "strings":`)
	require.Contains(t, string(src), "actionargs.Strings(value)")
}

func TestGeneratedLuaTypes_ArgsTableOptionalOnlyWithoutRequiredArgs(t *testing.T) {
	generated, err := generateLuaTypesSource(
		[]string{"ui.push", "ui.move"},
		map[string]map[string]string{
			"ui.push": {"options": "strings"},
			"ui.move": {"from": "string", "to": "string"},
		},
		map[string][]string{"ui.move": {"from", "to"}},
	)
	require.NoError(t, err)

	content := string(generated)
	require.Contains(t, content, "---@field push fun(args?: {options?: string[]})")
	require.Contains(t, content, "---@field move fun(args: {from: string, to: string})")
}
