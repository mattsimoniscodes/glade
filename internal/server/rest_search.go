package server

import (
	"net/http"
	"slices"
	"strings"

	"github.com/glade-sh/glade/internal/soql"
	"github.com/glade-sh/glade/internal/sosl"
	"github.com/glade-sh/glade/internal/storage"
)

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request, version string) {
	a := s.dataAccess(r)
	source := r.URL.Query().Get("q")
	query, err := sosl.Parse(source)
	if a == nil && (err != nil || len(query.Returning) == 0 || s.Org == nil) {
		writeSalesforceError(w, errUnsupportedFeature, "Search/SOSL is not implemented in the local server")
		return
	}
	if err != nil {
		writeSalesforceError(w, errMalformedQuery, err.Error())
		return
	}
	view := *s.Org
	fields := make([][]string, len(query.Returning))
	contexts := make([]soql.ExecutionContext, len(query.Returning))
	api := strings.TrimPrefix(version, "v")
	for i, spec := range query.Returning {
		name, ok := storage.ResolveObjectName(*s.Org, spec.Object)
		if !ok || a != nil && !a.Object(name, "isAccessible") {
			writeJSON(w, http.StatusBadRequest, []salesforceError{{ErrorCode: "INVALID_TYPE", Message: soql.MissingObjectMessage(strings.ToLower(spec.Object))}})
			return
		}
		for _, expr := range spec.Fields {
			key := expr.Field
			if canonical, ok := storage.ResolveFieldName(s.Org.Objects[name].Definition, s.Org.Namespace, key); ok {
				key = canonical
			}
			fields[i] = append(fields[i], key)
		}
		contexts[i] = soql.ExecutionContext{APIVersion: api, UserID: s.currentUser(r, "").ID, RESTProjection: true, SeparateRelationshipIDs: true}
		if a == nil {
			continue
		}
		projection := soql.Query{Object: name, Fields: fields[i]}
		for _, order := range spec.OrderBy {
			projection.Order = append(projection.Order, soql.OrderSpec{Field: order.Field})
		}
		projection.Where = searchAccessCondition(spec.Where)
		if object, field := a.RestrictQuery(&view, &projection, &contexts[i]); object != "" {
			writeDeniedQuery(w, source, object, field)
			return
		}
	}
	groups, err := a.Search(source, api, view)
	if err != nil {
		writeSalesforceError(w, errMalformedQuery, err.Error())
		return
	}
	results := make([]map[string]any, 0)
	for i, rows := range groups {
		payload, err := s.searchPayload(rows, view, version, fields[i], contexts[i])
		if err != nil {
			writeQueryExecutionError(w, source, err, errInvalidField)
			return
		}
		results = append(results, payload...)
	}
	writeJSON(w, http.StatusOK, map[string]any{"searchRecords": results})
}

// searchPayload reads the selected fields of the found records as a query does.
// The rows of a search only hold what a save would write. A catalog row that no
// query finds by its Id keeps what the search gave.
func (s *Server) searchPayload(rows []storage.Record, view storage.OrgState, version string, fields []string, context soql.ExecutionContext) ([]map[string]any, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	query := soql.Query{Object: rows[0].Object, Fields: fields, Where: &soql.Condition{Field: "Id", Op: "IN"}}
	if !slices.Contains(fields, "Id") {
		query.Fields = append(slices.Clone(fields), "Id")
	}
	for _, row := range rows {
		query.Where.Values = append(query.Where.Values, storage.IDValue(row.ID))
	}
	read, err := soql.ExecuteWithCacheAndContext(view, query, nil, context)
	if err != nil {
		return nil, err
	}
	stored := make(map[storage.ID]storage.Record, len(read.Records))
	for _, row := range read.Records {
		stored[row.ID] = row
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if found, ok := stored[row.ID]; ok {
			out = append(out, s.queryRecordPayload(found, version, &query))
		} else {
			out = append(out, recordPayloadWithProjection(row, version, row.Object, row.ID, fields, true))
		}
	}
	return out, nil
}

// Carry only the referenced fields and subqueries into the SOQL access scan.
func searchAccessCondition(c *sosl.Condition) *soql.Condition {
	if c == nil {
		return nil
	}
	out := &soql.Condition{Field: c.Field, Subquery: c.Subquery}
	for i := range c.And {
		out.And = append(out.And, *searchAccessCondition(&c.And[i]))
	}
	for i := range c.Or {
		out.Or = append(out.Or, *searchAccessCondition(&c.Or[i]))
	}
	return out
}
