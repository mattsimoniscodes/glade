package sema

import (
	"github.com/glade-sh/glade/internal/diagnostic"
	"github.com/glade-sh/glade/internal/ir"
	"github.com/glade-sh/glade/internal/soql"
	"github.com/glade-sh/glade/internal/vm"
	"strings"
)

// Complex inline operands use the same lowered expressions as ordinary Apex.
// queryBindTypeDiagnostics compares their types.
func (c querySemanticsChecker) soqlBindExpressionDiagnostics(ctx queryTextContext, bindings map[string]string) []diagnostic.Diagnostic {
	operands, err := soql.BindExpressions(ctx.queryText)
	if err != nil {
		return nil
	}
	var diagnostics []diagnostic.Diagnostic
	for _, operand := range operands {
		if semaBindName(operand.Text) || c.hiddenBind(ctx, operand) {
			continue
		}
		expr, err := vm.CompileSOQLBindExpression(operand.Text)
		if err != nil {
			continue
		}
		message := c.soqlBindExpressionProblem(expr, bindings)
		if message != "" {
			diagnostics = append(diagnostics, ctx.diagnostic("GLADESEMA_QUERY_BIND", message, ":"+operand.Text, operand.Offset))
		}
	}
	return diagnostics
}

func (c querySemanticsChecker) soqlBindExpressionProblem(expr ir.Expr, bindings map[string]string) string {
	if expr.Kind == ir.ExprVariable {
		name := strings.Split(expr.Name, ".")[0]
		if _, ok := bindings[strings.ToLower(name)]; !ok && !c.isKnownType(strings.ToLower(name)) && !strings.EqualFold(name, "this") {
			return "Variable does not exist: " + name
		}
	}
	if expr.Left != nil {
		if problem := c.soqlBindExpressionProblem(*expr.Left, bindings); problem != "" {
			return problem
		}
	}
	if expr.Right != nil {
		if problem := c.soqlBindExpressionProblem(*expr.Right, bindings); problem != "" {
			return problem
		}
	}
	for _, arg := range expr.Args {
		if problem := c.soqlBindExpressionProblem(arg, bindings); problem != "" {
			return problem
		}
	}
	if expr.Kind == ir.ExprCall && expr.Left == nil && !strings.HasPrefix(expr.Callee, "__") && !strings.HasPrefix(expr.Callee, "new:") && !strings.HasPrefix(expr.Callee, "newlit:") {
		if root, _, ok := strings.Cut(expr.Callee, "."); ok {
			if _, bound := bindings[strings.ToLower(root)]; !bound && !c.isKnownType(strings.ToLower(root)) {
				return "Variable does not exist: " + root
			}
		}
	}
	if expr.Kind == ir.ExprCall && expr.Operator == "[]" && expr.Left != nil && len(expr.Args) == 1 {
		receiver := c.soqlBindExpressionType(*expr.Left, bindings)
		if strings.HasPrefix(strings.ToLower(strings.ReplaceAll(receiver, " ", "")), "map<") {
			return "Expression must be a list type: " + receiver
		}
		if _, list := queryBindCollectionElementType(receiver); list {
			typ := c.soqlBindExpressionType(expr.Args[0], bindings)
			if typ != "" && !strings.EqualFold(typ, "Integer") {
				return "List index must be of type Integer: " + typ
			}
		}
	}
	return ""
}

func (c querySemanticsChecker) soqlBindExpressionType(expr ir.Expr, bindings map[string]string) string {
	switch expr.Kind {
	case ir.ExprLiteral:
		return inferSemaArgType(expr.Value, bindings)
	case ir.ExprVariable:
		if typ, ok := bindings[strings.ToLower(expr.Name)]; ok {
			return typ
		}
		if root, field, ok := strings.Cut(expr.Name, "."); ok {
			if typ, bound := bindings[strings.ToLower(root)]; bound {
				return c.soqlBindMemberType(typ, field)
			}
			return c.soqlBindStaticType(root, field, false, 0)
		}
	case ir.ExprUnary:
		if expr.Left != nil {
			return c.soqlBindExpressionType(*expr.Left, bindings)
		}
		if expr.Right != nil {
			return c.soqlBindExpressionType(*expr.Right, bindings)
		}
	case ir.ExprBinary:
		if expr.Left != nil && expr.Right != nil {
			return ir.BinaryResultType(expr.Operator, c.soqlBindExpressionType(*expr.Left, bindings), c.soqlBindExpressionType(*expr.Right, bindings))
		}
	case ir.ExprCall:
		if strings.HasPrefix(expr.Callee, "__cast:") {
			return strings.TrimPrefix(expr.Callee, "__cast:")
		}
		if strings.HasPrefix(expr.Callee, "new:") {
			return strings.TrimPrefix(expr.Callee, "new:")
		}
		if strings.HasPrefix(expr.Callee, "newlit:") {
			return strings.TrimPrefix(expr.Callee, "newlit:")
		}
		if expr.Callee == "__ternary" && len(expr.Args) == 3 {
			return c.soqlBindExpressionType(expr.Args[1], bindings)
		}
		if expr.Callee == "__coalesce" && len(expr.Args) == 2 {
			typ := c.soqlBindExpressionType(expr.Args[0], bindings)
			if typ == "null" {
				return c.soqlBindExpressionType(expr.Args[1], bindings)
			}
			return typ
		}
		if expr.Left != nil {
			receiver := c.soqlBindExpressionType(*expr.Left, bindings)
			if strings.HasPrefix(expr.Callee, "__field:") || strings.HasPrefix(expr.Callee, "__safe_field:") {
				field := strings.TrimPrefix(strings.TrimPrefix(expr.Callee, "__safe_field:"), "__field:")
				return c.soqlBindMemberType(receiver, field)
			}
			method := strings.TrimPrefix(expr.Callee, "__safe_call:")
			if sig, ok := semaCollectionMethodSignature(receiver, method); ok {
				return sig.returnTypeForArity(len(expr.Args))
			}
			if strings.EqualFold(receiver, "String") && (strings.EqualFold(method, "toUpperCase") || strings.EqualFold(method, "toLowerCase")) {
				return "String"
			}
		} else if receiver, method, ok := strings.Cut(expr.Callee, "."); ok {
			typ, bound := bindings[strings.ToLower(receiver)]
			if !bound {
				return c.soqlBindStaticType(receiver, method, true, len(expr.Args))
			}
			if sig, ok := semaCollectionMethodSignature(typ, method); ok {
				return sig.returnTypeForArity(len(expr.Args))
			}
			if strings.EqualFold(typ, "String") && (strings.EqualFold(method, "toUpperCase") || strings.EqualFold(method, "toLowerCase")) {
				return "String"
			}
		}
	}
	return ""
}

func (c querySemanticsChecker) soqlBindMemberType(receiver, field string) string {
	if f, ok := c.field(receiver, field); ok {
		switch strings.ToLower(c.certainFieldType(receiver, f)) {
		case "text", "string", "textarea", "email", "phone", "url", "picklist":
			return "String"
		case "id", "reference":
			return "Id"
		case "integer":
			return "Integer"
		}
	}
	return ""
}
