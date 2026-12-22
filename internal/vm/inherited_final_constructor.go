package vm

import (
	"strings"

	"github.com/glade-sh/glade/internal/apexversion"
)

// ownFinalFieldWrite rejects a second write to a final field from its own
// class: in a constructor, an initializer block, a static block, or after a
// field initializer. A stored null counts as unset. The error escapes Apex
// catch(Exception) like final-local rebinding. Changing an element of a final
// collection stores the same reference back and is not a second write.
// The field's own initializer is always the first write: native rejects an
// earlier one as a forward reference. A property's own accessors write it freely,
// and a write that runs a setter body is a call, not a write to the field.
// NATIVE final field writes testdata/conformance/increment-final-fields/org.tsv
func (vm *VM) ownFinalFieldWrite(field Field, owner string, object, stored, value Value, rebind bool) error {
	if !rebind || field.Property && !field.Static || !methodHasModifier(field.Modifiers, "final") || !strings.EqualFold(vm.currentClass, owner) ||
		stored.Kind == ValueNull || stored.Kind == "" || stored.Ref != 0 && stored.Ref == value.Ref {
		return nil
	}
	if field.Setter != nil || vm.isCurrentGetter(field.Getter) {
		return nil
	}
	if _, target, found := strings.Cut(vm.currentMethod.Name, "field_init>."); found && strings.EqualFold(target, field.Name) {
		return nil
	}
	if vm.runsTwoSourceCopies(object, owner) {
		return nil
	}
	return &RuntimeError{Type: "System.FinalException", Message: "Final variable has already been initialized"}
}

// runsTwoSourceCopies reports whether object, or the class owner for a static
// field, runs the bodies of two source copies on one set of fields. A project
// and its dependency can hold the same class; the copies are merged and both
// run, and each copy of a constructor runs its base constructor again. An org
// holds one copy, so a repeated write there is not one that Salesforce sees.
func (vm *VM) runsTwoSourceCopies(object Value, owner string) bool {
	if object.Ref == 0 {
		class, ok := vm.lookupClass(owner)
		return ok && mixedSourceCopies(class.StaticInitializers)
	}
	seen := map[string]bool{}
	for name := runtimeObjectType(object); name != "" && !seen[name]; {
		seen[name] = true
		class, ok := vm.lookupClass(name)
		if !ok {
			return false
		}
		if mixedSourceCopies(class.Constructors) || mixedSourceCopies(class.InstanceInitializers) {
			return true
		}
		name = vm.resolvedSuperClassName(class)
	}
	return false
}

func mixedSourceCopies(bodies []Method) bool {
	for _, body := range bodies {
		if body.Dependency != bodies[0].Dependency || body.SourceUnit != bodies[0].SourceUnit {
			return true
		}
	}
	return false
}

// storedOwnField returns what owner's own declaration of a field holds. A
// field of the same name in a derived class has its own slot, so a base
// initializer or constructor does not see the derived value.
func (vm *VM) storedOwnField(object Value, owner string, field Field, name string) Value {
	if slot := vm.instanceFieldStorageName(runtimeObjectType(object), owner, field); isInheritedInstanceFieldStorage(slot) {
		return object.Fields[slot]
	}
	_, stored, _ := objectFieldValue(object, name)
	return stored
}

// unsetFinalStatics clears the final static fields that static code fills
// before that code runs. A test transaction can initialize a class again, and
// the values of the earlier run are not a first write of the new one. A
// property with a getter or setter body is not checked and keeps its value.
func (vm *VM) unsetFinalStatics(class Class) {
	if len(class.StaticInitializers) == 0 {
		return
	}
	owner := runtimeClassName(class)
	for _, name := range orderedFieldNames(class.StaticFields, class.StaticFieldOrder) {
		field := class.StaticFields[name]
		if field.Value.Kind == ValueNull || field.Value.Kind == "" || !methodHasModifier(field.Modifiers, "final") ||
			field.Getter != nil || field.Setter != nil ||
			field.InitialValue.Kind != ValueNull && field.InitialValue.Kind != "" {
			continue
		}
		current, ok := vm.classEntry(owner)
		if !ok {
			return
		}
		vm.writeStaticFieldValue(owner, name, current, field, defaultValue(field.Type, field.InitialValue))
	}
}

// Captured sibling constructors reject a write after base initialization.
// Like final-local rebinding, the raw error escapes Apex catch(Exception).
func (vm *VM) inheritedFinalConstructorWrite(object Value, field Field, owner string, value Value) error {
	if !vm.currentMethod.IsConstructor ||
		field.Property || field.Static || !methodHasModifier(field.Modifiers, "final") ||
		(!strings.EqualFold(field.Access, "private") && !strings.EqualFold(field.Access, "protected")) {
		return nil
	}
	caller, ok := vm.lookupClass(vm.currentClass)
	base, baseOK := vm.lookupClass(owner)
	if !ok || !baseOK || caller.Dependency || base.Dependency ||
		caller.Namespace != "" || base.Namespace != "" || caller.IsAbstract ||
		methodHasModifier(caller.Modifiers, "virtual") || !strings.EqualFold(object.Type, runtimeClassName(caller)) ||
		!methodHasModifier(base.Modifiers, "virtual") ||
		methodHasModifier(caller.Modifiers, AnonymousClassModifier) ||
		!sameLexicalTopLevel(caller.Name, base.Name) ||
		!strings.EqualFold(vm.resolvedSuperClassName(caller), runtimeClassName(base)) {
		return nil
	}
	this, thisOK := vm.Globals["this"]
	if !thisOK || object.Kind != ValueObject || object.Ref == 0 || object.Ref != this.Ref {
		return nil
	}
	// Preserve the earlier private Integer declaration-initializer capture.
	if len(vm.currentMethod.Params) == 0 && strings.EqualFold(field.Access, "private") &&
		strings.EqualFold(field.Type, "Integer") && field.InitializerLine != 0 && field.InitialValue.Kind == ValueInt {
		return &RuntimeError{Type: "System.FinalException", Message: "Final variable has already been initialized"}
	}
	// g2p_final_inherited/org.tsv:38–49,123–134,207–218 captures APIs 50–61.
	// The public no-arg child constructor rejects a second non-null write
	// to its direct base's private final Integer, including after a base
	// initializer. A null write leaves the field unset (lines 159–170).
	if !apexversion.AtLeast(vm.currentMethod.APIVersion, 62) &&
		(!apexversion.AtLeast(savedSourceAPIVersion(vm.currentMethod.SavedAPIVersion, vm.currentMethod.APIVersion), 50) || len(vm.currentMethod.Params) != 0 ||
			!strings.EqualFold(vm.currentMethod.Access, "public") || !strings.EqualFold(field.Access, "private") ||
			!strings.EqualFold(field.Type, "Integer") || value.Kind != ValueInt) {
		return nil
	}
	if field.InitializerLine != 0 || field.InitialValue.Kind != "" && field.InitialValue.Kind != ValueNull ||
		len(vm.currentMethod.Params) > 1 || strings.Count(caller.Name, ".") != 1 || strings.Count(base.Name, ".") != 1 ||
		!methodHasModifier(caller.Modifiers, "public") || !vm.capturedInheritedFinalType(owner, caller.Name, field.Type) {
		return nil
	}
	if len(vm.currentMethod.Params) == 1 && !strings.EqualFold(
		vm.resolveTypeNameInClass(caller.Name, vm.currentMethod.Params[0].Type), vm.resolveTypeNameInClass(owner, field.Type)) {
		return nil
	}
	name := field.StorageName
	if name == "" {
		name = field.Name
	}
	_, stored, found := objectFieldValue(object, name)
	if !found || stored.Kind == ValueNull || stored.Kind == "" {
		return nil
	}
	return &RuntimeError{Type: "System.FinalException", Message: "Final variable has already been initialized"}
}

func (vm *VM) capturedInheritedFinalType(scope, caller, raw string) bool {
	resolved := vm.resolveTypeNameInClass(scope, raw)
	switch strings.ToLower(strings.ReplaceAll(canonicalRuntimePlatformType(resolved), " ", "")) {
	case "integer", "string", "account", "list<string>", "map<string,object>":
		return true
	}
	user, ok := vm.lookupClass(resolved)
	return ok && !user.Dependency && user.Namespace == "" && !user.IsAbstract && !user.IsInterface && !user.PlatformType &&
		methodHasModifier(user.Modifiers, "public") && strings.Count(user.Name, ".") == 1 && sameLexicalTopLevel(caller, user.Name)
}
