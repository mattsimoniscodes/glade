package vm

import (
	"strings"

	"github.com/glade-sh/glade/internal/apexversion"
	"github.com/glade-sh/glade/internal/storage"
)

// Access under a profile comes from grants: the profile's own rows and the
// assigned permission sets. An object no grant lists has no access, and an
// optional custom field no grant lists has none even when its object does.
//
// NATIVE custom_profile_access/org.tsv: four deployed profiles on the
// Salesforce and Salesforce Platform licenses with no, partial and full
// grants, with empty, read-only, object and full permission sets, in describe,
// query, DML and stripInaccessible, istest 50.0-68.0.

// grantBasedProfile reports a profile whose access is exactly its grants: any
// profile on the Salesforce or Salesforce Platform license other than the
// administrator, and the standard profiles with their own captured defaults.
func (vm *VM) grantBasedProfile(profileName, profileID string) bool {
	switch profileName {
	case "", "System Administrator", "Read Only", "Standard User", "Standard Platform User", "Minimum Access - Salesforce":
		return false
	}
	return vm.profileHasLicense(profileID, "Salesforce") || vm.profileHasLicense(profileID, "Salesforce Platform")
}

// ungrantedObjectDenied reports an object that needs a grant. The caller has
// already found no grant for it.
func (vm *VM) ungrantedObjectDenied(user Value, profileName, profileID, profileSetID, objectName, method string) bool {
	if !vm.grantBasedProfile(profileName, profileID) {
		return false
	}
	switch method {
	case "isAccessible", "isCreateable", "isUpdateable", "isDeletable":
	default:
		return false
	}
	name, definition, ok := vm.describeObjectDefinition(objectName)
	if !ok {
		return false
	}
	if storage.IsCustomSettingDefinition(definition) {
		return vm.ungrantedCustomSettingDenied(user, profileSetID, name, method)
	}
	if vm.ordinaryCustomPermissionObject(name) || vm.ordinaryCustomEvent(name) {
		return true
	}
	return storage.PermissionableStandardObject(name) && !vm.platformLicenseDefaultObject(profileID, name)
}

// ungrantedCustomSettingDenied reports a custom setting the user may not use:
// it needs Customize Application or View All Custom Settings. Before 54.0 the
// setting still describes as accessible; its fields do not.
func (vm *VM) ungrantedCustomSettingDenied(user Value, profileSetID, objectName, method string) bool {
	_, definition, ok := vm.describeObjectDefinition(objectName)
	if !ok || !storage.IsCustomSettingDefinition(definition) ||
		vm.customSettingManagementPermission(user, profileSetID) || vm.viewsAllCustomSettings(user, profileSetID) {
		return false
	}
	return method != "isAccessible" || !apexversion.Before(vm.currentSourceExecutionPolicy().APIVersion, 54)
}

// describesFieldsUnreadable reports an object whose every field, Id and the
// system fields included, describes as not accessible because the user cannot
// read the object.
func (vm *VM) describesFieldsUnreadable(user Value, profileName, profileID, objectName string) bool {
	if !vm.grantBasedProfile(profileName, profileID) {
		switch profileName {
		case "Standard User", "Standard Platform User", "Minimum Access - Salesforce":
		default:
			return false
		}
	}
	if !vm.currentUserObjectPermission(objectName, "isAccessible") {
		return true
	}
	// A setting the user may not use is accessible before 54.0 only as an
	// object. No update permission tells it apart.
	return vm.ungrantedCustomSettingDenied(user, vm.profileOwnedPermissionSetID(profileID), objectName, "isUpdateable")
}

// runAsDescribeNeedsGrant reports an optional custom field an administrator
// describes inside System.runAs. It needs a grant on a custom and a standard
// object alike, at 50.0-68.0.
func (vm *VM) runAsDescribeNeedsGrant(api, objectName, fieldName string) bool {
	if vm.testContext == nil || vm.testContext.RunAsDepth == 0 || !(apexversion.Range{Since: 50, Until: 69}).Allows(api) ||
		!isCustomSchemaName(fieldName) || vm.customFieldHasIntrinsicAccess(objectName, fieldName) {
		return false
	}
	name, _, ok := vm.describeObjectDefinition(objectName)
	return vm.ordinaryCustomPermissionObject(objectName) || ok && storage.IsKnownStandardObject(name)
}

func (vm *VM) viewsAllCustomSettings(user Value, profileSetID string) bool {
	if userHasPermission(user, "ViewAllCustomSettings") {
		return true
	}
	for _, id := range append([]string{profileSetID}, vm.assignedPermissionSetIDs(stringField(user, "Id"))...) {
		if record, ok := vm.findOrgRecord("PermissionSet", storage.ID(id)); ok {
			if flag, ok := record.GetField("PermissionsViewAllCustomSettings"); ok && flag.Kind == storage.ValueBoolean && flag.Boolean {
				return true
			}
		}
	}
	return false
}

// ungrantedCustomFieldDenied reports an optional custom field. The caller has
// already found no grant for it.
func (vm *VM) ungrantedCustomFieldDenied(profileName, profileID, objectName, fieldName string) bool {
	if profileName != "Standard Platform User" && !vm.grantBasedProfile(profileName, profileID) {
		return false
	}
	_, field, ok := vm.sObjectFieldDefinition(objectName, fieldName)
	return ok && strings.HasSuffix(strings.ToLower(field.APIName), "__c") && !field.Required && !field.MasterDetail &&
		storage.FieldFlagValue(field.Permissionable, true)
}
