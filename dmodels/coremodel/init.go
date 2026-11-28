package coremodel

import (
	"reflect"
	"valluvapp/shared"
)

func init() {
	shared.RegisterModelTypes(
		MODULE_NAME,
		reflect.TypeOf(ManyToMany{}),
		reflect.TypeOf(UserPassword{}),
		reflect.TypeOf(Role{}),
		reflect.TypeOf(ScopeGroup{}),
		reflect.TypeOf(UserRoleAssignment{}),
		reflect.TypeOf(UserGroup{}),
		reflect.TypeOf(Attachment{}),
		reflect.TypeOf(AttachmentContent{}),
		reflect.TypeOf(Address{}),
		reflect.TypeOf(ReferenceData{}),
		reflect.TypeOf(SubCategory{}),
		reflect.TypeOf(Category{}),
		reflect.TypeOf(Product{}),
		reflect.TypeOf(Rate{}),
		reflect.TypeOf(ServiceRequestNote{}),
		reflect.TypeOf(ServiceRequest{}),
		reflect.TypeOf(UsageLedger{}),
	)
}
