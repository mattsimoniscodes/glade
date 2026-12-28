package server

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/glade-sh/glade/internal/dml"
	"github.com/glade-sh/glade/internal/storage"
)

// resolveExternalParent puts into the lookup the parent that an insert names by
// an external Id, and gives Salesforce's refusal where no record holds it. A
// caller with a data restriction keeps the earlier answer: no row has one.
// Below API 50.0 no row covers it either. Members are read in the order of their
// names, so that two missing keys give the same answer every time.
//
// NATIVE server/testdata/conformance/rest_lookup_bad_ids/keys.tsv key01-key06
// and keyFound and keyCase, at API 50.0, 62.0, 67.0 and 68.0.
func (s *Server) resolveExternalParent(r *http.Request, version string, record storage.Record, raw requestFields) *dml.Error {
	if capturedRESTMajor(version) == 0 || s.dataAccess(r) != nil {
		return nil
	}
	name, ok := storage.ResolveObjectName(*s.Org, record.Object)
	if !ok {
		return nil
	}
	definition := s.Org.Objects[name].Definition
	for _, member := range slices.Sorted(maps.Keys(raw)) {
		data := raw[member]
		if len(data) == 0 || data[0] != '{' {
			continue
		}
		field, lookup, ok := relationshipFieldByName(definition, member)
		if !ok || len(lookup.ReferenceTo) != 1 || suppliesReference(record, field) {
			continue
		}
		target, ok := storage.ResolveVisibleObjectName(*s.Org, lookup.ReferenceTo[0])
		var keys requestFields
		if !ok || json.Unmarshal(data, &keys) != nil {
			continue
		}
		delete(keys, "attributes")
		if len(keys) != 1 {
			continue
		}
		parent := s.Org.Objects[target]
		for sent, encoded := range keys {
			key, keyField, found := storage.ResolveFieldDefinition(parent.Definition, s.Org.Namespace, sent)
			if !found || !keyField.ExternalID {
				continue
			}
			value, err := decodeStorageValue(encoded)
			if err != nil || value.Kind != storage.ValueString || value.String == "" {
				continue
			}
			switch _, id, matches := findExternalIDRecord(nil, parent, key, keyField, value); matches {
			case 0:
				return &dml.Error{StatusCode: "INVALID_FIELD", Fields: []string{}, Message: fmt.Sprintf("Foreign key external ID: %s not found for field %s in entity %s", value.String, key, target)}
			case 1:
				delete(record.Fields, member)
				record.Fields[field] = storage.IDValue(id)
			}
		}
	}
	return nil
}
