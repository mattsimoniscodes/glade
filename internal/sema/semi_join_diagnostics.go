package sema

import (
	"errors"
	"fmt"
	"strings"

	"github.com/glade-sh/glade/internal/diagnostic"
	"github.com/glade-sh/glade/internal/schema"
	"github.com/glade-sh/glade/internal/soql"
)

// Saved and anonymous API 50–60 reject a child projection beside a scalar
// field inside this semi-join before reporting its two-level nesting.
func semiJoinHasDeepChildProjection(condition soql.Condition) bool {
	if query := condition.Subquery; query != nil && len(query.Fields) == 1 && soql.ChildQueryDepth(*query) > 1 {
		return true
	}
	for _, child := range condition.And {
		if semiJoinHasDeepChildProjection(child) {
			return true
		}
	}
	for _, child := range condition.Or {
		if semiJoinHasDeepChildProjection(child) {
			return true
		}
	}
	return false
}

func semiJoinCompileDiagnosticMessage(ctx queryTextContext, err error) (string, bool) {
	var captured *soql.SemiJoinError
	if errors.As(err, &captured) {
		if captured.CompileMessage != "" {
			return captured.CompileMessage, true
		}
		if captured.CompileObject != "" {
			if offset := selectObjectOffset(ctx.queryText, captured.CompileObject, 2); offset >= 0 {
				return semiJoinNativeDiagnostic(ctx, captured.Message, captured.CompileObject, offset, true).NativeMessage, true
			}
		}
		return captured.Message, true
	}
	return "", false
}

// semiJoinRefusal gives a rejected semi-join of a static query its deployment
// position: the opening bracket, wherever the query stands. A semi-join inside
// another one also has the excerpt of the printed query, with the caret under
// the object of the inner select.
//
// NATIVE soql_semi_join_refusal internal/apextest/testdata/conformance/soql_semi_join_refusal/deploy.tsv deploy 50.0, 62.0, 68.0
func (c querySemanticsChecker) semiJoinRefusal(ctx queryTextContext, err error, item diagnostic.Diagnostic) diagnostic.Diagnostic {
	var captured *soql.SemiJoinError
	if c.anonymousRoute || ctx.file == "" || !errors.As(err, &captured) || captured.CompileMessage != "" {
		return item
	}
	item = ctx.atOpeningBracket(item)
	if captured.CompileObject != "" {
		offset := semiJoinNestedObjectOffset(ctx.queryText, captured.CompileObject)
		if offset < 0 {
			return item
		}
		item = c.deployedQueryProblem(ctx, item, offset, captured.Message)
		item.Message = item.NativeMessage
	}
	return item
}

// semiJoinNestedObjectOffset finds the object of a select inside a semi-join:
// two parentheses deep, or three inside a child relationship query.
func semiJoinNestedObjectOffset(query, object string) int {
	if offset := selectObjectOffset(query, object, 2); offset >= 0 {
		return offset
	}
	return selectObjectOffset(query, object, 3)
}

func selectObjectOffset(query, object string, selectDepth int) int {
	spans := newSemaCodeSpans(query)
	depth := 0
	for i := 0; i < len(query); i++ {
		if !spans.contains(i) {
			continue
		}
		switch query[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth != selectDepth || !wordAtFold(query, i, "FROM") {
			continue
		}
		offset := i + len("FROM")
		for offset < len(query) && isWhitespace(query[offset]) {
			offset++
		}
		end := offset + len(object)
		if end <= len(query) && strings.EqualFold(query[offset:end], object) && (end == len(query) || !isQueryIdentPart(query[end])) {
			return offset
		}
	}
	return -1
}

func (c querySemanticsChecker) semiJoinOperandDiagnostic(objectName string, condition soql.Condition, ctx queryTextContext, cursor int) (diagnostic.Diagnostic, bool) {
	if condition.Subquery == nil {
		return diagnostic.Diagnostic{}, false
	}
	fieldName := soql.SemiJoinOperandField(objectName, condition.Field)
	field, known := c.field(objectName, fieldName)
	prefix, _, dotted := strings.Cut(fieldName, ".")
	_, _, relationship := c.relationshipField(objectName, prefix)
	if !c.hasFieldMetadata(objectName) {
		// Named-class indexes can mark standard objects partial. The complete
		// catalog still decides known standard operands; unknown org-owned
		// fields/relationships keep the existing incomplete-metadata boundary.
		provider := semaStandardSObjectFieldProviderFor(objectName)
		if provider == nil {
			return diagnostic.Diagnostic{}, false
		}
		field, known = provider.lookup(fieldName)
		relationship = false
		if dotted {
			provider.visit(func(candidate schema.Field) {
				if strings.EqualFold(candidate.RelationshipName, prefix) && len(candidate.ReferenceTo) > 0 {
					relationship = true
				}
			})
		}
		if !known && !relationship {
			return diagnostic.Diagnostic{}, false
		}
	}
	reference := len(field.ReferenceTo) > 0 && (strings.EqualFold(field.Type, "Reference") || strings.EqualFold(field.Type, "Lookup") || strings.EqualFold(field.Type, "MasterDetail"))
	rejection := soql.SemiJoinOperandRejection(objectName, condition.Field, known, reference, dotted && relationship)
	if rejection == nil {
		return diagnostic.Diagnostic{}, false
	}
	offset := findQueryIdentifier(ctx.queryText, condition.Field, cursor)
	return semiJoinNativeDiagnostic(ctx, rejection.Message, condition.Field, offset, dotted), true
}

// The captured compiler excerpts differ from the existing compact query
// diagnostics. Keep their native projection separate from source ranges and
// dynamic QueryException text. Captures cover zero or one preceding simple bind.
func semiJoinNativeDiagnostic(ctx queryTextContext, message, token string, offset int, excerpt bool) diagnostic.Diagnostic {
	item := ctx.diagnostic("GLADESEMA_QUERY_CONTRACT", message, token, offset)
	item.NativeMessage = message
	if !excerpt || offset < 0 {
		return item
	}
	column := offset + 3
	binds := semaInlineBindPattern.FindAllStringSubmatchIndex(maskInlineQueryComments(ctx.queryText[:offset]), -1)
	if len(binds) > 1 {
		return ctx.nativeSOQLDiagnostic("GLADESEMA_QUERY_CONTRACT", message, token, offset, true)
	}
	if len(binds) == 1 {
		// The single preceding bind occupies eight columns in these native excerpts.
		column += 8 - (binds[0][1] - binds[0][0])
	}
	start := max(0, column-31)
	for start > 0 && !isWhitespace(ctx.queryText[start-1]) {
		start--
	}
	end := min(len(ctx.queryText), column+30)
	for end < len(ctx.queryText) && !isWhitespace(ctx.queryText[end]) {
		end++
	}
	leading := ""
	if ctx.file == "" {
		leading = "\n"
	}
	item.NativeMessage = fmt.Sprintf("%s%s\n%s^\nERROR at Row:1:Column:%d\n%s", leading, ctx.queryText[start:end], strings.Repeat(" ", max(0, column-1-start)), column, message)
	return item
}
