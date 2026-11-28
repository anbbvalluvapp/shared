package hcprovidermodel

import (
	"reflect"
	"valluvapp/shared"
)

func init() {
	shared.RegisterModelTypes(
		MODULE_NAME,
		reflect.TypeOf(Patient{}),
		reflect.TypeOf(ServiceItem{}),
		reflect.TypeOf(TreatmentPackage{}),
		reflect.TypeOf(Admission{}),
		reflect.TypeOf(EncounterCharge{}),
	)
}
