package vm

import (
	"strings"

	"github.com/glade-sh/glade/internal/apexlang"
	"github.com/glade-sh/glade/internal/apexversion"
	"github.com/glade-sh/glade/internal/ir"
	"github.com/glade-sh/glade/internal/soql"
	"github.com/glade-sh/glade/internal/storage"
)

type sourceExecutionPolicy struct {
	APIVersion  string
	DataMode    string
	SharingMode string
	Trigger     bool
}

func (vm *VM) currentSourceExecutionPolicy() sourceExecutionPolicy {
	version := ""
	if vm != nil {
		version = strings.TrimSpace(vm.currentMethod.APIVersion)
	}
	dataMode := "SYSTEM_MODE"
	if apexversion.Enabled(version, apexversion.SecureDefaults) {
		dataMode = "USER_MODE"
	}
	trigger := vm != nil && vm.currentTrigger
	sharingMode := "without sharing"
	if vm != nil {
		sharingMode = vm.currentSharingMode()
	}
	return sourceExecutionPolicy{
		APIVersion:  version,
		DataMode:    dataMode,
		SharingMode: sharingMode,
		Trigger:     trigger,
	}
}

func (vm *VM) defaultAccessLevelMode() string {
	return vm.currentSourceExecutionPolicy().DataMode
}

func (vm *VM) defaultAccessLevel() Value {
	return accessLevelValue(vm.defaultAccessLevelMode())
}

func (vm *VM) recordSharingApplies(accessLevel Value) bool {
	if databaseAccessLevelSecurityMode(accessLevel) == "USER_MODE" {
		return true
	}
	return vm != nil && !vm.currentTrigger && strings.EqualFold(vm.currentSharingMode(), "with sharing")
}

func (vm *VM) resolveDMLMode(mode ir.DMLMode) string {
	switch mode {
	case ir.DMLModeUser:
		return "USER_MODE"
	case ir.DMLModeSystem:
		return "SYSTEM_MODE"
	default:
		return vm.defaultAccessLevelMode()
	}
}

// inTopLevelAnonymousSource identifies the active body, even if a saved
// class or trigger was invoked by the same Execute Anonymous request.
func (vm *VM) inTopLevelAnonymousSource() bool {
	return vm != nil && vm.testContext == nil && vm.currentClass == "" &&
		vm.currentMethod.ClassName == "" && !vm.currentTrigger
}

// inAnonymousBlockSource also accepts the methods and classes declared in the
// anonymous block itself. A saved class or trigger it reaches is not included.
func (vm *VM) inAnonymousBlockSource() bool {
	if vm.inTopLevelAnonymousSource() {
		return true
	}
	if vm == nil || vm.testContext != nil || vm.currentTrigger {
		return false
	}
	if vm.currentMethod.anonymousLocal {
		return true
	}
	owner, ok := vm.classForAccess(vm.currentClass)
	return ok && methodHasModifier(owner.Modifiers, AnonymousClassModifier)
}

// recordTypeDMLMode: top-level anonymous Apex checks record types like
// USER_MODE at every API version. It rejects a record type the running
// user's profile does not see and accepts an explicit null without a default
// (record_type_visibility anonymous rows at 62.0 and 67.0; a class at 62.0
// keeps SYSTEM_MODE). Other access checks keep the source policy.
func (vm *VM) recordTypeDMLMode(mode string) string {
	if vm.inTopLevelAnonymousSource() {
		return "USER_MODE"
	}
	return mode
}

var scratchUngrantedRecordTypeAPIs = apexversion.Range{Since: 50, Until: 69}

// scratchUngrantedRecordTypesApply: a record type project setup marked
// scratch-ungranted (dml.ScratchUngrantedRecordTypesKey) is unavailable to the
// running user, for the omitted-RecordTypeId default, the SOQL formula reader
// and describe, when any code in the active chain runs at APIs 50.0-68.0: the
// current code, or a caller (anonymous block, class or trigger) whose own
// source API is in range. standard_recordtype_routes captures each route at
// one API. The mixed rows (standard_recordtype_mixed_api/org.tsv) show a 49.0
// class called from 68.0 anonymous Apex sees RT unavailable, a 68.0 class
// called from 49.0 anonymous Apex inserts without the RT default, and a 49.0
// Queueable run by Test.stopTest() in a 68.0 test sees RT unavailable. A chain
// entirely below 50.0 is not captured and keeps the baseline.
func (vm *VM) scratchUngrantedRecordTypesApply() bool {
	return vm.scratchUngrantedCallers > 0 || scratchUngrantedRecordTypeAPIs.Allows(vm.currentSourceExecutionPolicy().APIVersion)
}

// scratchUngrantedDescribeApply: describe reports a scratch-ungranted record
// type unavailable when the chain does (scratchUngrantedRecordTypesApply), or
// when a describe earlier in the same transaction already reported it so.
// bla_mixapi_desc_anon49 (standard_recordtype_mixed_api/org.tsv:7): 49.0
// anonymous Apex calls the 68.0 class, then the 49.0 class, and both see RT
// unavailable. bla_sticky_desc_istest49 (org.tsv:10): the same order in a
// 49.0 @IsTest method. bla_sticky_desc_async_q49_from_t49 (org.tsv:11): the
// mark carries into a 49.0 Queueable run by Test.stopTest() in that test.
// Only a describe sets this; DML, formulas and code that ran without a
// describe do not (not captured).
func (vm *VM) scratchUngrantedDescribeApply() bool {
	return vm.scratchUngrantedDescribed || vm.scratchUngrantedRecordTypesApply()
}

// scratchUngrantedRecordTypeChecksApply: an Apex insert or update that names
// a scratch-ungranted record type checks it as unavailable only when every
// code in the chain runs at 50.0-68.0: the current code and each caller whose
// API is known. bla_mixapi_cls68_rt_anon49 and bla_mixapi_cls68_upd_anon49
// (standard_recordtype_mixed_api/org.tsv:6 and :8): a 68.0 class called from
// 49.0 anonymous Apex inserts with RecordTypeId=RT and updates to RT. The
// single-API routes (standard_recordtype_unassigned, standard_recordtype_routes)
// keep their checks. An omitted RecordTypeId follows
// scratchUngrantedRecordTypesApply instead (bla_mixver_nort, org.tsv:4).
func (vm *VM) scratchUngrantedRecordTypeChecksApply() bool {
	return vm.scratchGrantedCallers == 0 && scratchUngrantedRecordTypeAPIs.Allows(vm.currentSourceExecutionPolicy().APIVersion)
}

// enterScratchUngrantedCaller counts the code making a call by its own source
// API: in the captured range, or known and outside it. The returned func
// undoes it.
func (vm *VM) enterScratchUngrantedCaller(callerAPI string) func() {
	if scratchUngrantedRecordTypeAPIs.Allows(callerAPI) {
		vm.scratchUngrantedCallers++
		return func() { vm.scratchUngrantedCallers-- }
	}
	if _, ok := apexversion.Major(callerAPI); ok {
		vm.scratchGrantedCallers++
		return func() { vm.scratchGrantedCallers-- }
	}
	return func() {}
}

// checksPersonRecordTypeGrant: a USER_MODE insert naming a person record type
// the running user is not granted fails at 68.0 on the anonymous and @IsTest
// routes (lookup_filter_relationship_paths). The same unassigned insert passes
// at 50.0-67.0, and person_record_type_identity accepts explicit person types
// at 62.0 and 67.0.
func (vm *VM) checksPersonRecordTypeGrant() bool {
	return (apexversion.Range{Since: 68}).Allows(vm.currentSourceExecutionPolicy().APIVersion)
}

// Explicit access arguments have an anonymous-only boundary. Source defaults
// and a WITH SYSTEM_MODE suffix in a dynamic query are separate contracts.
func (vm *VM) validateExplicitAccessLevel(accessLevel Value) error {
	if databaseAccessLevelSecurityMode(accessLevel) == "SYSTEM_MODE" && vm.inTopLevelAnonymousSource() {
		return newExceptionError("System.SecurityException", "Cannot use SYSTEM_MODE access level in anonymous execution of Apex.")
	}
	return nil
}

// Anonymous SYSTEM_MODE rejection follows syntax checks for bound locators.
// locator_system_precedence covers simple projections, COUNT and Id binds
// at APIs 50–68. auth_flow_default_query_bind_callers also covers simple projections.
func (vm *VM) boundLocatorSystemModeCapturedShape(raw string) bool {
	if vm == nil || !(apexversion.Range{Since: 50, Until: 69}).Allows(vm.currentMethod.APIVersion) {
		return false
	}
	query, err := soql.Parse(raw)
	if err != nil || len(query.Fields) != 1 || query.SecurityMode != "" || len(query.ChildQueries) != 0 ||
		len(query.Typeofs) != 0 || (!query.Count && len(query.Aggregates) != 0) || len(query.GroupBy) != 0 ||
		query.Having != nil || len(query.Order) != 0 || query.HasOffset || query.ForUpdate || query.ForView ||
		query.ForReference || query.AllRows || query.UsingScope != "" || query.DataCategoryGroup != "" ||
		query.DataCategoryOperator != "" || query.DataCategoryName != "" || (query.HasLimit && query.Limit != 1) {
		return false
	}
	if query.Count && !strings.EqualFold(query.Fields[0], "COUNT()") {
		return false
	}
	if !query.Count {
		field := query.Fields[0]
		if field == "" || strings.IndexFunc(field, func(r rune) bool {
			return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_')
		}) >= 0 {
			return false
		}
	}
	if query.Where == nil {
		return true
	}
	where := query.Where
	return strings.EqualFold(where.Field, "Id") && where.Op == "=" && !where.Not &&
		len(where.And) == 0 && len(where.Or) == 0 && !where.Range && where.Subquery == nil &&
		where.Value.Kind == storage.ValueID && strings.HasPrefix(string(where.Value.ID), ":")
}

// C137_046/048/050/051/088/090/092/093 capture anonymous query and
// countQuery SYSTEM_MODE argument rejections at 59/62/66/67/68. The access
// boundary precedes query execution and Database.query's scalar COUNT error.
func (vm *VM) validateSOQLAccessLevel(raw string, accessLevel Value) error {
	if err := vm.validateExplicitAccessLevel(accessLevel); err != nil {
		if query, parseErr := vm.parseSOQLAt(raw); parseErr == nil && query.SecurityMode == "" &&
			vm.missingSOQLNamespacedColumn(query) != nil {
			return err
		}
	}
	if databaseAccessLevelSecurityMode(accessLevel) != "SYSTEM_MODE" || vm.testContext != nil ||
		vm.currentClass != "" || vm.currentMethod.ClassName != "" || vm.currentTrigger ||
		!vm.anonymousSystemModeQueryShape(raw) {
		return nil
	}
	switch vm.currentMethod.APIVersion {
	case "59.0", "62.0", "66.0", "67.0", "68.0":
		return vm.validateExplicitAccessLevel(accessLevel)
	default:
		return nil
	}
}

func (vm *VM) validateSOQLCallAccess(callee string, args []Value) error {
	canonical, ok := canonicalBuiltinStaticCall(callee)
	if !ok || (canonical != "Database.query" && canonical != "Database.countQuery") ||
		!vm.shouldUseBuiltinStaticPrecedence(callee, canonical) {
		return nil
	}
	if len(args) == 2 && args[0].Kind == ValueString && isDatabaseAccessLevelValue(args[1]) {
		if canonical == "Database.countQuery" {
			query, err := vm.parseSOQLAt(args[0].Text)
			if err != nil || !query.Count {
				return nil // Non-count validation has no precedence capture.
			}
		}
		return vm.validateSOQLAccessLevel(args[0].Text, args[1])
	}
	return nil
}

// Only the captured flat Id-scoped projection/COUNT shapes opt into the early
// boundary. Invalid syntax, missing binds and other queries keep their existing
// validation order until their rejection twins have native answers.
func (vm *VM) anonymousSystemModeQueryShape(raw string) bool {
	query, err := vm.parseSOQLAt(raw)
	if err != nil || vm.Org == nil || query.SecurityMode != "" || len(query.ChildQueries) != 0 ||
		len(query.Typeofs) != 0 || (!query.Count && len(query.Aggregates) != 0) || len(query.GroupBy) != 0 ||
		query.Having != nil || len(query.Order) != 0 || query.HasLimit || query.HasOffset ||
		query.ForUpdate || query.ForView || query.ForReference || query.AllRows || query.UsingScope != "" {
		return false
	}
	where := query.Where
	if where == nil || !strings.EqualFold(where.Field, "Id") || where.Op != "=" || where.Not ||
		len(where.And) != 0 || len(where.Or) != 0 || where.Range || where.Subquery != nil {
		return false
	}
	if where.Value.Kind != storage.ValueID || !strings.HasPrefix(string(where.Value.ID), ":") {
		return false
	}
	bound, err := vm.lookup(strings.TrimPrefix(string(where.Value.ID), ":"))
	boundID := bound.Text
	if bound.Kind == ValueObject && bound.Type == "Id" {
		boundID, err = platformScalarText(bound, "Id")
	} else if bound.Kind != ValueString {
		return false
	}
	if err != nil || validateApexID(boundID) != nil {
		return false // Missing, null and non-Id binds have no precedence capture.
	}
	objectName, ok := vm.resolveObjectName(query.Object)
	if !ok {
		return false
	}
	if !query.Count {
		if len(query.Fields) < 1 || len(query.Fields) > 3 || !strings.EqualFold(query.Fields[0], "Id") {
			return false
		}
		definition := vm.Org.Objects[objectName].Definition
		for _, field := range query.Fields[1:] {
			name, found := storage.ResolveFieldName(definition, vm.Org.Namespace, field)
			if !found || definition.Fields[name].Type != storage.FieldString {
				return false
			}
		}
	}
	return vm.validateDynamicSOQLBindSyntax(raw, query.Count) == nil && vm.validateDynamicSOQLBinds(raw, Null) == nil
}

func (vm *VM) validateDynamicQueryAccessLevel(queryText string, accessLevel Value) error {
	if err := vm.validateExplicitAccessLevel(accessLevel); err != nil {
		return err
	}
	if query, err := vm.parseSOQLAt(queryText); err == nil {
		if strings.EqualFold(query.SecurityMode, "USER_MODE") || strings.EqualFold(query.SecurityMode, "SYSTEM_MODE") {
			return newExceptionError("SecurityException", "Cannot use the WITH AccessLevel clause in dynamic queries that also specify an access level.")
		}
		// R089: at the floor USER_MODE cannot combine with SECURITY_ENFORCED.
		// API 67 instead rejects the removed clause in the query route.
		if strings.EqualFold(query.SecurityMode, "SECURITY_ENFORCED") &&
			databaseAccessLevelSecurityMode(accessLevel) == "USER_MODE" &&
			!apexversion.Enabled(vm.currentMethod.APIVersion, apexversion.SecureDefaults) {
			return newExceptionError("SecurityException", "Cannot use the WITH SECURITY_ENFORCED clause in queries using USER_MODE access level.")
		}
	}
	return nil
}

func (vm *VM) validateUserModePermissionSetFeature() error {
	if vm != nil && vm.Org != nil && vm.Org.HasFeature("ApexUserModeWithPermset") {
		return nil
	}
	return newExceptionError("SecurityException", "Custom AccessLevel usage requires ApexUserModeWithPermset enabled in a scratch org.")
}

// inUserRunAsFrame reports whether the current source opened the active
// runAs(User) block. A method called by that block has its own sharing policy.
func (vm *VM) inUserRunAsFrame() bool {
	n := len(vm.runAsFrameDepths)
	return n > 0 && vm.runAsFrameDepths[n-1] == len(vm.callStack)
}

func (vm *VM) currentSharingMode() string {
	if vm == nil {
		return "without sharing"
	}
	if vm.currentTrigger {
		return "without sharing"
	}
	// A runAs(User) block enforces that user's record sharing for its own
	// statements, whatever the sharing keyword of the class that holds the
	// block (hidden_record_grid HidWithoutShare rows, APIs 62.0-67.0). Code the
	// block calls keeps its own declaration.
	if vm.inUserRunAsFrame() && apexversion.AtLeast(vm.currentMethod.APIVersion, 62) {
		return "with sharing"
	}
	// Native test invocations enforce sharing in the test method itself,
	// including a class declared without sharing. Ordinary helpers still use
	// their own declarations and the effective caller frame below.
	if entry := vm.testExecutionEntry; entry != nil &&
		strings.EqualFold(vm.currentClass, entry.className) && len(vm.callStack) == entry.depth {
		if class, ok := vm.lookupClass(vm.currentClass); ok && class.IsTest {
			return "with sharing"
		}
	}
	if vm.currentMethod.SourceContextBound {
		switch strings.ToLower(strings.TrimSpace(vm.currentMethod.SharingMode)) {
		case "with sharing", "without sharing":
			return strings.ToLower(strings.TrimSpace(vm.currentMethod.SharingMode))
		case "inherited sharing":
			if mode, ok := vm.nearestCallStackSharingMode(); ok {
				return mode
			}
			if mode := strings.TrimSpace(vm.entrySharingMode); mode != "" {
				return mode
			}
		}
		if apexversion.Enabled(vm.currentMethod.APIVersion, apexversion.SecureDefaults) {
			return "with sharing"
		}
		if mode, ok := vm.nearestCallStackSharingMode(); ok {
			return mode
		}
		if mode := strings.TrimSpace(vm.entrySharingMode); mode != "" {
			return mode
		}
		return "without sharing"
	}
	if vm.currentClass == "" && len(vm.callStack) == 0 && vm.entrySharingMode == "" {
		if vm.currentMethod.APIVersion == "" || !apexversion.Enabled(vm.currentMethod.APIVersion, apexversion.SecureDefaults) {
			return "without sharing"
		}
		return "with sharing"
	}
	if mode, ok := vm.classSharingMode(vm.currentClass); ok {
		if mode != "inherited sharing" {
			return mode
		}
		if mode, ok := vm.nearestCallStackSharingMode(); ok {
			return mode
		}
		if mode := strings.TrimSpace(vm.entrySharingMode); mode != "" {
			return mode
		}
		if apexversion.Enabled(vm.currentMethod.APIVersion, apexversion.SecureDefaults) {
			return "with sharing"
		}
		return "without sharing"
	}
	if !apexversion.Enabled(vm.currentMethod.APIVersion, apexversion.SecureDefaults) {
		if mode, ok := vm.nearestCallStackSharingMode(); ok {
			return mode
		}
		if mode := strings.TrimSpace(vm.entrySharingMode); mode != "" {
			return mode
		}
	}
	if apexversion.Enabled(vm.currentMethod.APIVersion, apexversion.SecureDefaults) {
		return "with sharing"
	}
	return "without sharing"
}

func (vm *VM) classSharingMode(className string) (string, bool) {
	seen := map[string]bool{}
	secureDefault := false
	for strings.TrimSpace(className) != "" {
		if len(seen) > 0 {
			key := apexlang.LowerName(className)
			if seen[key] {
				break
			}
			seen[key] = true
		}
		class, ok := vm.lookupClass(className)
		if !ok {
			break
		}
		secureDefault = secureDefault || apexversion.Enabled(class.APIVersion, apexversion.SecureDefaults)
		switch {
		case methodHasModifier(class.Modifiers, "with sharing"):
			return "with sharing", true
		case methodHasModifier(class.Modifiers, "without sharing"):
			return "without sharing", true
		case methodHasModifier(class.Modifiers, "inherited sharing"):
			return "inherited sharing", true
		}
		parent := vm.resolvedSuperClassName(class)
		if parent != "" && len(seen) == 0 {
			seen[apexlang.LowerName(className)] = true
		}
		className = parent
	}
	if secureDefault {
		return "with sharing", true
	}
	return "", false
}
