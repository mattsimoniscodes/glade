package dml

import (
	"crypto/rand"
	"errors"
	"fmt"
	"html"
	"strings"

	"github.com/glade-sh/glade/internal/storage"
)

// An input of an action never becomes null because Glade cannot read its value: the
// element fails and names the flow, the input and the resource, as a written value and
// an input of a subflow do (flow_value.go). An input that is empty stays null.
//
// The reader of a null cannot always tell why it is null. These stay null: a reference
// that names no global variable and that nothing in the interview holds, such as the
// record of an element that did not run, and a formula with an empty operand.

// flowActionUnreadError is an input that Glade cannot read. The element fails with it as
// it is, on every route.
type flowActionUnreadError struct{ err error }

func (e *flowActionUnreadError) Error() string { return e.err.Error() }
func (e *flowActionUnreadError) Unwrap() error { return e.err }

func flowActionUnreadOf(err error) error {
	var unread *flowActionUnreadError
	if errors.As(err, &unread) {
		return unread.err
	}
	return nil
}

func flowActionInputUnread(action, flow, input, what string) error {
	if what == "" {
		return nil
	}
	return &flowActionUnreadError{err: unreadError("action", action, flow, "fills "+input+" with", what)}
}

const flowActionFailed = "its action failed"

// Unread is the error for an input whose value is null or missing only because Glade
// cannot read it, and nil for every other input.
func (c FlowActionContext) Unread(action string, input storage.WorkflowFieldUpdate) error {
	if c.unread == nil {
		return nil
	}
	// NATIVE flow_action_answers/org.tsv 8.Aq8_auto_boom. An assigned
	// variable has its own value, even if its producer failed.
	if c.InterviewStartAPI != "" {
		reference := strings.TrimSpace(input.SourceField)
		if reference == "" {
			reference = strings.TrimSpace(input.UnreadReference)
		}
		if root, _, dotted := strings.Cut(reference, "."); dotted && c.frame.failed[flowFrameKey(root)] == flowActionFailed {
			message := "The flow failed to access the value for " + reference + " because it hasn't been set or assigned."
			return &flowActionUnreadError{err: &flowInterviewApexFault{err: errors.New(message), detail: message}}
		}
	}
	return flowActionInputUnread(action, c.frame.flow, input.Name, c.unread(input))
}

// flowActionInputWhat names what Glade cannot read in an input, or is empty.
func (e *Engine) flowActionInputWhat(input storage.WorkflowFieldUpdate, record storage.Record, definition storage.ObjectDefinition, frame *flowFrame) string {
	if formula := strings.TrimSpace(input.Formula); formula != "" {
		return e.flowFormulaUnread(formula, frame)
	}
	if input.LiteralValue != "" || input.FlowLiteralString {
		return ""
	}
	source := strings.TrimSpace(input.SourceField)
	if source == "" && strings.TrimSpace(input.UnreadReference) == "" {
		return ""
	}
	read := e.flowReadReference(input.UnreadReference, source, record, definition, frame, false)
	switch {
	case read.state == flowUnread:
		if _, known := e.flowActionGlobal(read.resource, frame); known {
			return ""
		}
		return read.what()
	case read.state == flowUnsaid && neverRead(source):
		return source
	case read.state == flowUnsaid && frame != nil:
		// A default that the loader did not understand stands until the first value.
		key := flowFrameKey(source)
		if variable, declared := frame.variables[key]; declared && variable.DefaultUnknown && !frame.assigned[key] {
			return "the default of " + variable.Name
		}
	}
	return ""
}

// NATIVE flow_action_answers/org.tsv 5.* and 6.*. Direct references and
// the defaults they stand for share the reader used by action formulas.
func (e *Engine) flowActionGlobal(reference string, frame *flowFrame) (storage.Value, bool) {
	if frame != nil && frame.apexInterview && frame.interviewStart && !e.EarlierRefusalsOnly && e.Org != nil {
		switch strings.ToLower(strings.TrimSpace(reference)) {
		case "$api.session_id":
			return storage.StringValue("********"), true
		case "$flow.interviewguid":
			// Allocate once per local interview, even if several actions read it.
			if frame.interviewGUID == "" {
				var id [20]byte
				rand.Read(id[:])
				frame.interviewGUID = fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
			}
			return storage.StringValue(frame.interviewGUID), true
		case "$system.origindatetime":
			return storage.DateTimeValue("1900-01-01T00:00:00Z"), true
		case "$api.partner_server_url_620":
			origin, err := storage.NormalizeOrgDomainURL(e.Org.DomainURL)
			if err == nil && origin != "" {
				if id, ok := e.flowGlobalValue("$Organization.Id"); ok {
					return storage.StringValue(origin + "/services/Soap/u/62.0/" + id.String), true
				}
			}
		}
		if strings.HasPrefix(reference, "$Setup.") {
			return e.flowContextFormulaValue(reference, frame)
		}
	}
	return e.flowGlobalValue(reference)
}

// flowGlobalValue reads the global variables for which the formulas and the defaults of
// Glade have a reader, where a flow names one by itself. The Id of the organization has
// 15 characters (the capture flow-record-filters, section 2).
func (e *Engine) flowGlobalValue(reference string) (storage.Value, bool) {
	if e == nil || e.Org == nil {
		return storage.Value{}, false
	}
	reference = strings.TrimSpace(reference)
	parser := formulaParser{org: e.Org, userID: e.systemUserID(), setupUserID: e.systemUserID()}
	root, _, _ := strings.Cut(strings.ToLower(reference), ".")
	switch root {
	case "$label":
		value, ok := parser.customLabelValue(reference)
		return formulaStoredText(value), ok
	case "$profile":
		if strings.EqualFold(reference, "$Profile.Name") {
			value := parser.profileNameValue()
			return formulaStoredText(value), value.kind == formulaString
		}
	case "$organization":
		value, ok := EvaluateFieldDefaultGlobal(e.Org, storage.Field{Type: storage.FieldString, DefaultValue: reference, DefaultValueFromMetadata: true}, func() string { return "" })
		return value, ok && value.Kind != storage.ValueNull
	}
	return storage.Value{}, false
}

func formulaStoredText(value formulaValue) storage.Value {
	if value.kind != formulaString {
		return storage.NullValue()
	}
	return storage.StringValue(value.text)
}

// flowFormulaUnread names what Glade cannot read in a formula: a global variable without
// a reader, which the formula would take for an empty value, or the whole formula when
// it has no result although every operand has a value.
func (e *Engine) flowFormulaUnread(formula string, frame *flowFrame) string {
	if frame == nil || e.Org == nil {
		return ""
	}
	tokens := tokenizeFormula(html.UnescapeString(formula))
	var operands []string
	for i, token := range tokens {
		if token.typ != formulaTokenIdent || i+1 < len(tokens) && tokens[i+1].typ == formulaTokenSymbol && (tokens[i+1].text == "(" || tokens[i+1].text == ":") {
			continue
		}
		operands = append(operands, token.text)
		if neverRead(token.text) && !e.flowFormulaReads(token.text, frame) {
			return token.text
		}
	}
	if _, ok := e.flowActionFormula(formula, frame); ok {
		return ""
	}
	for _, operand := range operands {
		if value, ok := e.flowContextFormulaValue(operand, frame); !ok || value.Kind == storage.ValueNull || value.Kind == storage.ValueString && value.String == "" {
			return ""
		}
	}
	return flowFormulaResource + formula
}

// flowFormulaReads reports a global variable that the formulas of a flow read.
func (e *Engine) flowFormulaReads(reference string, frame *flowFrame) bool {
	root, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(reference)), ".")
	switch root {
	case "$permission", "$objecttype":
		return true
	case "$setup":
		parser := formulaParser{org: e.Org, setupUserID: e.systemUserID()}
		_, ok := parser.setupFieldValue(reference)
		return ok
	case "$organization":
		if !frame.apexInterview || !frame.interviewStart {
			return false
		}
	}
	_, known := e.flowActionGlobal(reference, frame)
	return known
}

// flowActionInputsError is the error for the first input of a standard action that Glade
// cannot read, or fallback.
func (e *Engine) flowActionInputsError(flow string, action storage.FlowAction, record storage.Record, definition storage.ObjectDefinition, frame *flowFrame, fallback error) error {
	for _, input := range action.Inputs {
		if err := flowActionInputUnread(action.Name, flow, input.Name, e.flowActionInputWhat(input, record, definition, frame)); err != nil {
			return flowActionUnreadOf(err)
		}
	}
	return fallback
}
