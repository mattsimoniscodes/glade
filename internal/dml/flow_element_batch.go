package dml

import (
	"errors"
	"strings"

	"github.com/glade-sh/glade/internal/storage"
)

// A save phase owns its query charges. Subflow calls and successive loop
// iterations are distinct visits even when they use the same element.
type flowQueryKey struct{ path, kind, name string }

func (e *Engine) chargeFlowQuery(frame *flowFrame, kind, name string) error {
	// An interview that Apex starts counts no query, as in v0.5.4: a flow over
	// the limit fails there with a catchable FlowException, which Glade does
	// not raise (flow_lookup_null_assignment/shapes/org.tsv).
	if e.FlowHost == nil || frame != nil && frame.autolaunched {
		return nil
	}
	if frame != nil && frame.savePath != "" {
		key := flowQueryKey{frame.savePath, kind, name}
		if e.flowQueries[key] {
			return nil
		}
		if e.flowQueries == nil {
			e.flowQueries = make(map[flowQueryKey]bool)
		}
		e.flowQueries[key] = true
	}
	return e.FlowHost.ChargeFlowQuery()
}

// NATIVE flow_parent_counter/org.tsv:2-13 istest 50.0 62.0 67.0 68.0.
// Complete a rule for all matching rows before the next rule reads the store.
func (e *Engine) ApplyRecordFlowBatch(records []storage.Record, workflowDone bool, after func(int, AutomationResult) error) (bool, error) {
	if len(records) < 2 || e.flowBatch == nil || e.Org == nil {
		return false, nil
	}
	name := records[0].Object
	def := e.Org.Objects[name].Definition
	if len(def.FlowRules) == 0 || len(def.FlowRules) == 1 && !flowNeedsRounds(def.FlowRules[0]) {
		return false, nil
	}
	var rules []storage.FlowRule
	for _, r := range sortedFlowRules(def.FlowRules) {
		if !flowRuleIsProcess(r) && activeFlowForTrigger(r, "RecordAfterSave") {
			rules = append(rules, r)
		}
	}
	if len(rules) == 0 || len(rules) == 1 && len(def.FlowRules) > 1 && !flowNeedsRounds(rules[0]) {
		return false, nil
	}
	ids := make([]storage.ID, len(records))
	for i, row := range records {
		if row.Object != name || row.ID == "" {
			return false, nil
		}
		ids[i] = row.ID
	}
	created := e.CreatedAutomationIDs(ids)
	if !workflowDone && (len(def.AssignmentRules) > 0 || len(def.WorkflowRules) > 0 || e.Options.AssignmentRule != nil) {
		for i, id := range ids {
			changed, err := e.ApplyWorkflowPhase(name, id)
			if err != nil {
				return true, err
			}
			if changed {
				if err := after(i, AutomationResult{WorkflowUpdated: true}); err != nil {
					return true, err
				}
			}
		}
	}
	header := e.Options.AssignmentRule
	e.Options.AssignmentRule = nil
	defer func() { e.Options.AssignmentRule = header }()
	var refusals ProcessFailure
	for j := range rules {
		e.RestoreCreatedAutomation(created)
		run := func(i int, yield func(struct{}) bool) error {
			if yield != nil {
				e.flowBatch.pause = e.flowPause(yield)
				defer func() { e.flowBatch.pause = nil }()
			}
			id := ids[i]
			if refusals.Failed[id] {
				return nil
			}
			restore := e.beginCreatedAutomation(id)
			changed, err := e.applyFlowFieldUpdates(name, id, rules[j])
			restore()
			if err != nil && refusals.CollectFlowCustomError(id, err) {
				return nil
			}
			if err == nil && changed {
				return after(i, AutomationResult{FlowUpdated: true})
			}
			return err
		}
		if flowNeedsRounds(rules[j]) {
			if err := runFlowRounds(len(ids), run, e.finishFlowRound); err != nil {
				return true, err
			}
		} else {
			for i := range ids {
				if err := run(i, nil); err != nil {
					return true, err
				}
			}
		}
		if err := e.SaveFlowTargets(); err != nil {
			return true, err
		}
	}
	e.syncOrgIDSequences()
	if len(refusals.Failed) > 0 {
		return true, &refusals
	}
	return true, nil
}

// HasRecordFlow reports whether this operation needs record flow phases.
func HasRecordFlow(def storage.ObjectDefinition, op string) bool {
	for i := range def.FlowRules {
		r := &def.FlowRules[i]
		if !r.Active {
			continue
		}
		if op == "delete" {
			if strings.EqualFold(r.TriggerType, beforeDeleteFlowTrigger) {
				return true
			}
		} else if strings.EqualFold(r.TriggerType, "RecordBeforeSave") || strings.EqualFold(r.TriggerType, "RecordAfterSave") {
			if op == "insert" && strings.EqualFold(r.RecordTriggerType, "Update") || op == "update" && strings.EqualFold(r.RecordTriggerType, "Create") {
				continue
			}
			return true
		}
	}
	return false
}

var errDeleteRowByRow = errors.New("dml: delete row by row")

// deleteWithFlowsFirst runs the before-delete interviews of all rows while the
// whole batch is still visible, then deletes the rows. It does so only when
// every row goes. A row can be refused by its interview, by the save of the
// writes the interviews hold, or by the delete after them, and a refused row
// keeps nothing of its flows. So the attempt is taken back and false returned:
// each row then runs its flows and is deleted on its own.
func (e *Engine) deleteWithFlowsFirst(rows []storage.Record, runs *SaveRuns) (results []Result, done bool) {
	if len(rows) < 2 || e.FlowDML == nil {
		return nil, false
	}
	name := rows[0].Object
	if !hasActiveBeforeDeleteFlow(e.Org.Objects[name].Definition) {
		return nil, false
	}
	for _, row := range rows {
		if row.Object != name {
			return nil, false
		}
	}
	publish := func(bool) {}
	if e.ChangeObserver != nil && e.ChangeCheckpoint == nil {
		publish = e.bufferChanges()
	}
	finish := e.beginDMLTransaction(e.IsolationJournal == nil, true)
	restoreHostEffects := func() {}
	if e.DeleteSideEffectCheckpoint != nil {
		restoreHostEffects = e.DeleteSideEffectCheckpoint()
	}
	defer func() {
		var cause error
		if !done {
			cause = errDeleteRowByRow
		}
		if err := finish(cause); err != nil {
			restoreHostEffects()
		}
		publish(done)
	}()
	ctx := runs.deleteContext(e)
	if !e.prepareDeleteFlows(rows, ctx) {
		return nil, false
	}
	results = make([]Result, len(rows))
	for i, row := range rows {
		if err := e.deleteOneWithContext(row, ctx); err != nil {
			return nil, false
		}
		results[i] = Result{ID: row.ID, Success: true}
	}
	return results, true
}

// prepareDeleteFlows runs the direct rows' before-delete interviews and saves
// their held writes. Cascades retain their own validation and flow callbacks.
func (e *Engine) prepareDeleteFlows(rows []storage.Record, ctx *deleteContext) bool {
	name := rows[0].Object
	object := e.Org.Objects[name]
	ctx.flowDone = make(map[storage.ID]bool, len(rows))
	outer := e.flowBatch
	e.flowBatch = &flowWriteBatch{targets: &flowSaveCohort{recordTriggered: true}}
	defer func() { e.flowBatch = outer }()
	for _, row := range rows {
		id, stored, found := storage.LookupRecordByID(object.Records, row.ID)
		if !found || stored.System.IsDeleted || stored.System.Locked && !e.canEditLockedRecord(name) || e.validateObjectID(object.Definition, row) != nil || ctx.flowDone[id] {
			continue
		}
		if err := e.validateDeleteTarget(name, id, id, map[string]bool{name + ":" + string(id): true}, ctx, nil); err != nil {
			continue
		}
		ctx.flowDone[id] = true
		if err := e.applyBeforeDeleteFlowsWithReferences(name, stored, ctx); err != nil {
			return false
		}
	}
	return e.SaveFlowTargets() == nil
}
