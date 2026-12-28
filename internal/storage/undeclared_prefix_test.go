package storage

import "testing"

func TestUndeclaredPrefixReadsLocalNames(t *testing.T) {
	item := ObjectDefinition{APIName: "Item__c", Fields: map[string]Field{"Code__c": {APIName: "Code__c"}, "lib__Only__c": {APIName: "lib__Only__c"}}}
	for _, tc := range []struct {
		declared            []string
		name, object, field string
	}{
		{nil, "pkg", "Item__c", "Code__c"},
		{[]string{"other"}, "PKG", "Item__c", "Code__c"},
		{[]string{"Pkg"}, "pkg", "", ""},
	} {
		org := NewOrgState()
		org.Objects["Item__c"] = ObjectState{Definition: item}
		org.Objects["lib__Note__c"] = ObjectState{Definition: ObjectDefinition{APIName: "lib__Note__c"}}
		org.Metadata.DeclaredPackages = tc.declared
		if got, _ := ResolveObjectName(org, tc.name+"__Item__c"); got != tc.object {
			t.Errorf("declared %q: object %q, want %q", tc.declared, got, tc.object)
		}
		if got, _ := ResolveQueryFieldName(&org, item, tc.name+"__Code__c"); got != tc.field {
			t.Errorf("declared %q: field %q, want %q", tc.declared, got, tc.field)
		}
		// Another package's name is no local name, and a path has its own object.
		if got, ok := ResolveObjectName(org, tc.name+"__Note__c"); ok {
			t.Errorf("read %q of another package", got)
		}
		for _, field := range []string{"__Only__c", "__Missing__c"} {
			if got, ok := ResolveQueryFieldName(&org, item, tc.name+field); ok {
				t.Errorf("%s read %q", field, got)
			}
		}
		if got, ok := ResolveQueryFieldName(&org, item, "Parent."+tc.name+"__Code__c"); ok {
			t.Errorf("path read %q", got)
		}
		if got, ok := ResolveObjectName(org, "sobjectfieldmap:"+tc.name+"__Item__c"); ok {
			t.Errorf("an internal mark read %q", got)
		}
	}
}

// v0.5.4 found no object of a project with a namespace of its own under
// another prefix.
func TestUndeclaredPrefixLeavesNamespacedProjectAlone(t *testing.T) {
	org := NewOrgState()
	org.Namespace = "own"
	org.Objects["own__Item__c"] = ObjectState{Definition: ObjectDefinition{APIName: "own__Item__c"}}
	if got, ok := ResolveObjectName(org, "pkg__Item__c"); ok {
		t.Errorf("pkg__Item__c read %q", got)
	}
	field := ObjectDefinition{APIName: "Account", Fields: map[string]Field{"own__Code__c": {APIName: "own__Code__c"}}}
	if got, ok := ResolveQueryFieldName(&org, field, "pkg__Code__c"); ok {
		t.Errorf("pkg__Code__c read %q", got)
	}
	for _, name := range []string{"Item__c", "own__Item__c"} {
		if got, _ := ResolveObjectName(org, name); got != "own__Item__c" {
			t.Errorf("%s read %q", name, got)
		}
	}
}

// Glade marks a value of a describe result with the name of its object behind
// a word and a colon. Such a mark is no custom name under a package prefix.
func TestMarkOfAValueHasNoPackagePrefix(t *testing.T) {
	org := NewOrgState()
	org.Objects["Item__c"] = ObjectState{Definition: ObjectDefinition{APIName: "Item__c"}}
	for _, namespace := range []string{"", "acme"} {
		org.Namespace = namespace
		for _, mark := range []string{"sobjectfieldmap:acme__Item__c", "sobject-populated-fields:pkg__Item__c", "pkg ns__Item__c", ":__Item__c"} {
			if got, ok := ResolveObjectName(org, mark); ok {
				t.Errorf("namespace %q: %q is read as %s", namespace, mark, got)
			}
			if got, ok := org.UndeclaredLocalName(mark); ok {
				t.Errorf("namespace %q: %q has the local name %s", namespace, mark, got)
			}
		}
		if got, ok := ResolveObjectName(org, "p2_kg__Item__c"); !ok || got != "Item__c" {
			t.Errorf("namespace %q: a prefix with a digit and an underscore reads %q %t", namespace, got, ok)
		}
	}
}
