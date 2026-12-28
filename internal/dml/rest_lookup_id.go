package dml

import (
	"strings"

	"github.com/glade-sh/glade/internal/storage"
)

// validateRESTLookupID refuses a value of a custom lookup that a REST insert
// gave and no record holds: an Id of the parent's type is not to be had, an Id
// of another object is of the wrong type, and anything else is no Id.
//
// NATIVE server/testdata/conformance/rest_lookup_bad_ids/org.tsv rest01-rest12
// and prefix.tsv own01-own08, at API 50.0, 62.0, 67.0 and 68.0.
func (e *Engine) validateRESTLookupID(definition storage.ObjectDefinition, name string, field storage.Field, id storage.ID) error {
	if !e.Options.ValidateLookupInsertIDs || !hasSuffixFold(definition.APIName, "__c") || storage.IsCustomSettingDefinition(definition) || len(field.ReferenceTo) != 1 {
		return nil
	}
	target, ok := storage.ResolveObjectName(*e.Org, field.ReferenceTo[0])
	if !ok || !hasSuffixFold(target, "__c") {
		return nil
	}
	parent := e.Org.Objects[target].Definition
	if parent.KeyPrefix == "" || storage.IsCustomSettingDefinition(parent) {
		return nil
	}
	text := string(id)
	// The sixth character of a Salesforce Id is reserved and zero.
	issued := storage.ValidateID(id) == nil && text[5] == '0' && (len(text) == 15 || storage.ID18(text[:15]) == text)
	if issued && strings.HasPrefix(text, parent.KeyPrefix) {
		return inaccessibleLookupIDError(id)
	}
	label := field.Label
	if label == "" {
		label = name
	}
	if issued {
		if !e.Org.HasDMLKeyPrefix(text[:3]) {
			return nil
		}
		return dmlErrorf("FIELD_INTEGRITY_EXCEPTION", []string{name}, "%s: id value of incorrect type: %s", label, storage.ID18(text))
	}
	// The message spells the value as HTML. It completes 15 characters to 18
	// only where they are not those of an Id.
	spelled := strings.ReplaceAll(text, "&", "&amp;")
	if len(spelled) == 15 && storage.ValidateID(storage.ID(spelled)) != nil {
		spelled = storage.ID18(spelled)
	}
	return dmlErrorf("MALFORMED_ID", []string{name}, "%s: id value of incorrect type: %s", label, spelled)
}
