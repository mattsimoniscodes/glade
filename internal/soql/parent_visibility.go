package soql

import (
	"slices"
	"strings"
	"unicode"

	"github.com/glade-sh/glade/internal/storage"
)

// A parent that sharing hides from the reader shows its name and nothing else.
// The child keeps its lookup, and a filter reads the stored parent.
//
// NATIVE external_sharing/org.tsv XfCcBTest kin 50.0,62.0 (with sharing): the
// name of a hidden parent shows, its own parent is null, a filter on the names
// matches. job_sharing/org.tsv JsTXW readSync 67.0,68.0 (user mode is the
// default): the name shows. g2p_runas_filtered_query_visibility/org.tsv
// relationRows: ReportsTo.FirstName shows and ReportsTo.LastName filters.
// hierarchy_sharing/org.tsv H01-H04: without its name the parent is null.

// SelectsPath reports whether the SELECT list of q or of a child query holds a
// path at all.
func (q Query) SelectsPath() bool {
	dotted := func(field string) bool { return strings.IndexByte(field, '.') >= 0 }
	return len(q.Typeofs) != 0 || slices.ContainsFunc(q.Fields, dotted) || slices.ContainsFunc(q.GroupBy, dotted) ||
		slices.ContainsFunc(q.HavingAggregates, func(aggregate Aggregate) bool { return dotted(aggregate.Field) }) ||
		slices.ContainsFunc(q.ChildQueries, func(child ChildQuery) bool { return child.Query.SelectsPath() })
}

// ReadsParents reports whether the SELECT list of q itself, without its child
// queries, reads a path to an object that test accepts.
func (q Query) ReadsParents(org *storage.OrgState, objectName string, test func(object string) bool) bool {
	reads := func(expression, relationship string) bool {
		if relationship == "" && strings.IndexByte(expression, '.') < 0 {
			return false
		}
		// An expression names its paths between parentheses and commas.
		for path := range strings.FieldsFuncSeq(expression, func(r rune) bool {
			return r != '.' && r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}) {
			if relationship != "" {
				path = relationship + "." + path
			}
			if strings.IndexByte(path, '.') >= 0 && pathReadsParent(org, objectName, path, test) {
				return true
			}
		}
		return false
	}
	for _, field := range q.Fields {
		if reads(field, "") {
			return true
		}
	}
	for _, field := range q.GroupBy {
		if reads(field, "") {
			return true
		}
	}
	for _, aggregate := range q.HavingAggregates {
		if reads(aggregate.Field, "") {
			return true
		}
	}
	for _, spec := range q.Typeofs {
		for _, fields := range spec.When {
			for _, field := range fields {
				if reads(field, spec.Relationship) {
					return true
				}
			}
		}
		for _, field := range spec.Else {
			if reads(field, spec.Relationship) {
				return true
			}
		}
	}
	return false
}

func pathReadsParent(org *storage.OrgState, objectName, path string, test func(object string) bool) bool {
	canonical, ok := storage.ResolveObjectName(*org, objectName)
	if !ok {
		return false
	}
	definition := org.Objects[canonical].Definition
	if base, ok := stripQualifiedCurrentObjectField(*org, definition, path); ok {
		path = base
	}
	relationship, rest, ok := strings.Cut(path, ".")
	if !ok {
		return false
	}
	for _, relation := range matchingParentRelations(org, definition, relationship) {
		for _, parent := range relation.ParentObjects {
			name, ok := storage.ResolveObjectName(*org, parent)
			if ok && (test(name) || pathReadsParent(org, name, rest, test)) {
				return true
			}
		}
	}
	return false
}

// lookupHidden reports whether the lookup points to a hidden parent.
func lookupHidden(org storage.OrgState, relation storage.Relationship, id storage.ID) bool {
	for _, name := range relation.ParentObjects {
		canonical, ok := storage.ResolveObjectName(org, name)
		if !ok {
			continue
		}
		if parent, found := lookupParent(org, canonical, org.Objects[canonical], id); found {
			parent.Object = canonical
			return !org.ParentVisible(canonical, callbackRecord(canonical, parent))
		}
	}
	return false
}

// hiddenParentShows reports whether a field of a hidden parent stays readable:
// its name, the parts that the name of a person consists of, and the object
// that a polymorphic lookup points to, which the Id of the lookup tells.
func hiddenParentShows(parent storage.ObjectDefinition, polymorphic bool, field string) bool {
	for _, name := range [...]string{"Name", "FirstName", "MiddleName", "LastName", "Suffix"} {
		if strings.EqualFold(field, name) {
			return true
		}
	}
	if polymorphic && strings.EqualFold(field, "Type") {
		return true
	}
	// CaseNumber names a Case.
	flag, known := storage.StandardFieldNameFlag(parent, field)
	return known && flag
}

// projectHiddenParent projects a path that reads more of a hidden parent than
// its name, and reports false for every other path. The parent is null, or
// keeps its name if one of the fields or of the TYPEOF branch selects it.
// output is the path under which the value goes out.
func projectHiddenParent(org storage.OrgState, record storage.Record, path, output string, fields []projectionField, typeof string, branch []string, projected map[string]storage.Value) bool {
	parts := strings.Split(path, ".")
	current := record
	for i, relationship := range parts[:len(parts)-1] {
		_, parent, ok := parentRelationshipRecord(org, current, relationship)
		if !ok {
			return false
		}
		if org.ParentVisible(parent.Object, callbackRecord(parent.Object, parent)) {
			current = parent
			continue
		}
		definition := org.Objects[parent.Object].Definition
		relations := matchingParentRelations(&org, org.Objects[current.Object].Definition, relationship)
		polymorphic := len(relations) != 0 && relations[0].Polymorphic
		shows := func(rest []string) bool {
			// The access of the user to the hidden parent is an answer of its own.
			return strings.EqualFold(rest[0], "UserRecordAccess") ||
				len(rest) == 1 && hiddenParentShows(definition, polymorphic, rest[0])
		}
		rest := parts[i+1:]
		if shows(rest) {
			return false
		}
		prefix := parts[:i+1]
		keeps := func(other string) bool {
			names := strings.Split(other, ".")
			return len(names) > len(prefix) && slices.EqualFunc(names[:len(prefix)], prefix, strings.EqualFold) && shows(names[len(prefix):])
		}
		kept := slices.ContainsFunc(fields, func(field projectionField) bool {
			if field.isExpr {
				return false
			}
			name := field.raw
			if base, ok := stripQualifiedCurrentObjectField(org, org.Objects[record.Object].Definition, name); ok {
				name = base
			}
			return keeps(name)
		}) || slices.ContainsFunc(branch, func(field string) bool { return keeps(typeof + "." + field) })
		at := strings.Join(prefix, ".")
		if !kept {
			// Keep the parents reached before the hidden one.
			projectRelationshipIDs(org, record, at, projected)
			projected[at] = storage.NullValue()
			return true
		}
		if len(rest) == 1 && strings.EqualFold(rest[0], "Id") {
			// The lookup of the child holds the same Id.
			return false
		}
		projected[at+"."+strings.Split(output, ".")[i+1]] = storage.NullValue()
		return true
	}
	return false
}
