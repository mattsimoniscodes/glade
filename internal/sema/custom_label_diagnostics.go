package sema

import (
	"strings"

	"github.com/glade-sh/glade/internal/diagnostic"
	"github.com/glade-sh/glade/internal/typesys"
)

func semaCustomLabelDiagnostic(typ typesys.TypeSymbol, name string, scope irSemaScope, model *semaTypeMemberView, start int, source string) (diagnostic.Diagnostic, bool) {
	if model == nil || model.state == nil || model.state.base == nil || !model.state.base.customLabelsKnown || !semaIRCustomLabelReference(name, scope, model, typ.Name) {
		return diagnostic.Diagnostic{}, false
	}
	root, _, _ := strings.Cut(strings.TrimSpace(name), ".")
	if semaProjectTypeShadowsPlatform(model, root) {
		return diagnostic.Diagnostic{}, false
	}
	label := strings.TrimSpace(name[strings.LastIndexByte(name, '.')+1:])
	key := label
	if typ.Namespace != "" {
		key = typ.Namespace + "__" + label
	}
	parts := strings.Split(name, ".")
	undeclared := ""
	if len(parts) == 4 || len(parts) == 3 && strings.EqualFold(root, "Label") {
		namespace := parts[len(parts)-2]
		if strings.EqualFold(namespace, "Site") {
			return diagnostic.Diagnostic{}, false
		}
		if !strings.EqualFold(namespace, "c") {
			for _, managed := range model.state.base.managedLabelNamespaces {
				if strings.EqualFold(namespace, managed) {
					return diagnostic.Diagnostic{}, false
				}
			}
			key = namespace + "__" + label
			if !strings.EqualFold(namespace, typ.Namespace) && !semaHasLabelsOf(model.state.base.customLabelNames, namespace) {
				undeclared = namespace
			}
		}
	}
	if model.state.base.customLabelNames[normalizeName(key)] {
		return diagnostic.Diagnostic{}, false
	}
	message := "External string does not exist: " + label
	end := start + max(1, len(name))
	if at, last, found := semaIRNameSpan(source, start, name); found {
		start, end = at, last
	}
	return diagnostic.Diagnostic{
		Severity:      diagnostic.Error,
		Code:          "GLADESEMA013",
		Message:       message + semaUndeclaredLabelPackage(undeclared),
		NativeMessage: message,
		File:          typ.File,
		Range:         semaRange(source, start, end),
	}, true
}

// The local message names the way out for a package installed in the org.
func semaUndeclaredLabelPackage(namespace string) string {
	if namespace == "" {
		return ""
	}
	return ". If package " + namespace + " is installed in your org, add " + namespace + " to project.externalNamespaces in glade.yml, or declare its source as a dependency"
}

func semaHasLabelsOf(names map[string]bool, namespace string) bool {
	prefix := normalizeName(namespace + "__")
	for name := range names {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}
