package vm

import (
	"fmt"

	"github.com/glade-sh/glade/internal/dml"
	"github.com/glade-sh/glade/internal/storage"
)

// NATIVE upsert_order workflowOne and workflowOld. Apply rules in save
// order, then refire once, with just the rows whose fields changed.
func (vm *VM) runWorkflowBatch(engine *dml.Engine, records, old []storage.Record, result *Result) (*dml.ProcessFailure, error) {
	created := engine.CreatedWorkflowRecords(records)
	defer engine.RestoreCreatedAutomation(created)
	return vm.refireWorkflowChanges(engine, records[0].Object, records, old, created, result)
}

func (vm *VM) refireWorkflowChanges(engine *dml.Engine, objectName string, cohort, old []storage.Record, created map[storage.ID]bool, result *Result) (*dml.ProcessFailure, error) {
	var updatedIDs []storage.ID
	var updatedOld, prior []storage.Record
	// Trigger.old of the workflow refire is the record before the save, or on
	// create the record as workflow found it (bmp, ordsaves rows).
	for i, record := range cohort {
		if result != nil {
			appendTrace(result, "apex.automation.apply", "apex.automation", map[string]any{"object": objectName, "id": string(record.ID)})
		}
		found := record
		if i < len(old) {
			found = old[i]
		}
		if created[record.ID] {
			object := vm.Org.Objects[objectName]
			if _, stored, exists := storage.LookupRecordByID(object.Records, record.ID); exists {
				found = stored.Clone()
			}
		}
		_, stored, _ := storage.LookupRecordByID(vm.Org.Objects[objectName].Records, record.ID)
		updated, err := engine.ApplyWorkflowPhase(objectName, record.ID)
		if err != nil {
			return nil, err
		}
		if updated {
			updatedIDs = append(updatedIDs, record.ID)
			updatedOld = append(updatedOld, found)
			prior = append(prior, stored)
		}
	}
	engine.LandAutomationTotals()
	return vm.refireWorkflowTriggers(engine, objectName, updatedIDs, updatedOld, prior, result)
}

// refireWorkflowTriggers is the save of the rows that workflow rules changed.
// addError in its before update trigger refuses that row with its own error, in
// an all-or-none save too. The other rows of the workflow save run their
// triggers again without it, as in a partial save, and go on to the rest of the
// automation before the caller gives up its pass. prior holds the rows as the
// workflow found them, to take back what it wrote to a refused one. The failure
// returned names the refused rows; the caller owns the rollback of the save.
//
// NATIVE workflow_process_flow_turns/org.tsv TurnProbe.refire0 to refire3 @IsTest,
// tracked_note_transitions/org.tsv refire rest and ancestor_workflow_score/org.tsv
// refire1 rows @IsTest, all at 50.0, 62.0, 67.0 and 68.0. No row has a second
// refusal in the repeat, which ends the statement as before, or addError in the
// after update trigger, which is dropped as before (KNOWN-ISSUES). Code saved
// before API 50 keeps the answers of v0.5.4.
func (vm *VM) refireWorkflowTriggers(engine *dml.Engine, objectName string, ids []storage.ID, old, prior []storage.Record, result *Result) (*dml.ProcessFailure, error) {
	if engine.EarlierRefusalsOnly {
		return nil, vm.refireAutomationUpdateTriggersFor(engine, objectName, ids, old, result)
	}
	rows, before := vm.automationRefireRows(objectName, ids, old)
	if len(rows) == 0 {
		return nil, nil
	}
	// One row has nobody left to run again, so it needs no way back.
	var point *dml.SaveAttempt
	if len(rows) > 1 && vm.hasTriggerForDML(triggerTimingBefore, "update", rows) {
		point = vm.beginDMLRollbackPoint(true, false)
	}
	failures, err := vm.saveWorkflowRows(engine, rows, before, result)
	if err != nil || len(failures) == 0 {
		vm.finishDMLRollbackPoint(point)
		return nil, err
	}
	refused := &dml.ProcessFailure{Failed: refusedRowIDs(failures), RowResults: failures, Result: firstRefusal(rows, failures)}
	if rows, before = withoutRefusedRows(refused, rows, before); len(rows) == 0 {
		vm.finishDMLRollbackPoint(point)
		return refused, nil
	}
	if err := vm.restoreSaveAttempt(point); err != nil {
		return nil, err
	}
	vm.takeWorkflowBack(engine, rows[0].Object, refused, prior)
	failures, err = vm.saveWorkflowRows(engine, rows, before, result)
	if err != nil {
		return nil, err
	}
	if len(failures) > 0 {
		return nil, fmt.Errorf("workflow update trigger failed for %s: %s", rows[0].Object, firstRefusal(rows, failures).Error)
	}
	return refused, nil
}

// takeWorkflowBack gives the refused rows the values from before the workflow, so
// that the other rows do not find what was refused.
func (vm *VM) takeWorkflowBack(engine *dml.Engine, objectName string, refused *dml.ProcessFailure, prior []storage.Record) {
	storage.EnsureMutableObjectRecords(vm.Org, objectName)
	object := vm.Org.Objects[objectName]
	for _, row := range prior {
		if !refused.Failed[storage.IDIdentityKey(row.ID)] {
			continue
		}
		if id, stored, ok := storage.LookupRecordByID(object.Records, row.ID); ok {
			vm.isolationJournal.RecordUpdate(objectName, id, stored)
			object.PutRecord(id, row.Clone())
			engine.NoteAutomationWrite(objectName, stored, row)
		}
	}
	vm.Org.Objects[objectName] = object
	engine.LandAutomationTotals()
}

// saveWorkflowRows runs the update triggers of one attempt and returns the
// errors of the rows that the before trigger refuses.
func (vm *VM) saveWorkflowRows(engine *dml.Engine, rows, before []storage.Record, result *Result) (map[storage.ID]dml.Result, error) {
	objectName := rows[0].Object
	records := vm.hydrateUpdateTriggerRecords(rows, before)
	vm.applyBeforeDMLDerivedFields(records)
	failures, err := vm.runTriggers(triggerTimingBefore, "update", records, before, result)
	if err != nil {
		return nil, dmlExceptionFromTriggerError("update", err)
	}
	var refused map[storage.ID]dml.Result
	if hasDMLFailures(failures) {
		refused = make(map[storage.ID]dml.Result)
		for i, failure := range failures {
			if !failure.Success && failure.Error != "" {
				failure.ID = ""
				refused[storage.IDIdentityKey(records[i].ID)] = failure
			}
		}
		if records, before, _ = filterDMLInputs(records, before, nil, failures); len(records) == 0 {
			return refused, nil
		}
	}
	if err := vm.storeAutomationTriggerRecords(engine, objectName, records); err != nil {
		return nil, err
	}
	if _, err = vm.runTriggers(triggerTimingAfter, "update", records, before, result); err != nil {
		return nil, dmlExceptionFromTriggerError("update", err)
	}
	return refused, nil
}

// storeAutomationTriggerRecords stores what the before update triggers of an
// automation save left, and tells the engine when that changes a total.
func (vm *VM) storeAutomationTriggerRecords(engine *dml.Engine, objectName string, records []storage.Record) error {
	object := vm.Org.Objects[objectName]
	totals := len(engine.SummaryParents(objectName)) > 0
	var found []storage.Record
	for _, record := range records {
		if id, stored, ok := storage.LookupRecordByID(object.Records, record.ID); ok {
			vm.isolationJournal.RecordUpdate(objectName, id, stored)
			if totals {
				found = append(found, stored)
			}
		}
	}
	if err := vm.storeTriggerRecords(objectName, records); err != nil {
		return err
	}
	for _, prior := range found {
		if _, stored, ok := storage.LookupRecordByID(vm.Org.Objects[objectName].Records, prior.ID); ok {
			engine.NoteAutomationWrite(objectName, prior, stored)
		}
	}
	engine.LandAutomationTotals()
	return nil
}

func refusedRowIDs(failures map[storage.ID]dml.Result) map[storage.ID]bool {
	ids := make(map[storage.ID]bool, len(failures))
	for id := range failures {
		ids[id] = true
	}
	return ids
}

func firstRefusal(rows []storage.Record, failures map[storage.ID]dml.Result) dml.Result {
	for _, row := range rows {
		if failure, ok := failures[storage.IDIdentityKey(row.ID)]; ok {
			return failure
		}
	}
	return dml.Result{}
}

// joinRowRefusals adds the refused rows of a later phase of the same save. A row
// keeps its first error.
func joinRowRefusals(refused, later *dml.ProcessFailure) *dml.ProcessFailure {
	if refused == nil {
		return later
	}
	for row, failed := range later.Failed {
		id := storage.IDIdentityKey(row)
		if !failed || refused.Failed[id] {
			continue
		}
		failure, ok := later.RowResults[row]
		if !ok {
			failure = later.Result
		}
		refused.Failed[id], refused.RowResults[id] = true, failure
	}
	return refused
}

// rowRefusals is nil for a failure that names no row yet.
func rowRefusals(failure *dml.ProcessFailure) *dml.ProcessFailure {
	if len(failure.Failed) == 0 {
		return nil
	}
	return failure
}

// finishRefusedPass ends a pass whose workflow save refused rows. The records that
// the flows of the other rows create are saved first: their triggers run in this
// pass too, although it is given up.
//
// NATIVE workflow_process_flow_turns/org.tsv refire2 and refire3 rows (the F
// turns), @IsTest at 50.0, 62.0, 67.0 and 68.0
func (vm *VM) finishRefusedPass(engine *dml.Engine, refused *dml.ProcessFailure, records, old []storage.Record, err error, result *Result) error {
	if err == nil {
		// One insert for each object, as at the end of a pass that is kept.
		batches := engine.TakeFlowCreates()
		if len(batches) != 0 && len(old) == len(records) {
			orderUpdateFlowCreates(batches, records, old)
		}
		err = vm.saveFlowCreates(engine, batches, false, nil, result)
	}
	return workflowRefusal(refused, err)
}

// workflowRefusal is the outcome of a pass whose workflow save refused rows and
// whose other rows ended with err. An error that names no row stands alone.
func workflowRefusal(refused *dml.ProcessFailure, err error) error {
	if refused == nil {
		return err
	}
	if err != nil {
		later, ok := dml.FlowRowFailure(err)
		if !ok {
			return err
		}
		refused = joinRowRefusals(refused, later)
	}
	return refused
}

// withoutRefusedRows leaves the refused rows out of what follows in the pass.
// old may be shorter than records or empty.
func withoutRefusedRows(refused *dml.ProcessFailure, records, old []storage.Record) ([]storage.Record, []storage.Record) {
	if refused == nil {
		return records, old
	}
	kept, keptOld := make([]storage.Record, 0, len(records)), make([]storage.Record, 0, len(old))
	for i, record := range records {
		if refused.Failed[storage.IDIdentityKey(record.ID)] {
			continue
		}
		kept = append(kept, record)
		if i < len(old) {
			keptOld = append(keptOld, old[i])
		}
	}
	return kept, keptOld
}

// automationBeforeParents reports whether the automation of saved rows runs ahead
// of the parents that sum them: every workflow rule, process and after-save flow,
// whatever it writes. It depends on the object alone, so each way to save a row
// gives its parents the same view. Salesforce documents the roll-up as the step
// after all of these. An upsert shows it for a workflow and for a flow, whose
// created records run their triggers before the parent does.
//
// NATIVE upsert_order/org.tsv workflowOne and flowAfter, @IsTest at 50.0, 62.0,
// 67.0 and 68.0. Code saved before API 50 keeps the order it had.
func (vm *VM) automationBeforeParents(engine *dml.Engine, records []storage.Record) bool {
	if engine.EarlierRefusalsOnly {
		return false
	}
	for i, record := range records {
		if i > 0 && record.Object == records[i-1].Object {
			continue
		}
		definition := vm.Org.Objects[record.Object].Definition
		if (len(definition.WorkflowRules) > 0 || len(definition.FlowRules) > 0) && len(engine.SummaryParents(record.Object)) > 0 {
			return true
		}
	}
	return false
}

// automateSources is the one place where a save runs its automation before its
// parents have their turn. Whatever changed a summed field on the way, a rule, a
// flow or a trigger that one of them started, is in the totals afterwards.
func (vm *VM) automateSources(insertSize int, engine *dml.Engine, records, old []storage.Record, allOrNone bool, rollback *dml.SaveAttempt, result *Result) error {
	defer engine.BeginSourceAutomation()()
	err := vm.applyRemainingAutomation(insertSize, engine, records, old, allOrNone, rollback, result, false)
	if err == nil {
		engine.LandAutomationTotals()
	}
	return err
}
