package hcpayermodel

import (
	"reflect"
	"valluvapp/shared"
)

func init() {
	shared.RegisterModelTypes(
		MODULE_NAME,
		reflect.TypeOf(Dependent{}), //this should walk and register everything that dependent is related to
		reflect.TypeOf(Policy{}),
		reflect.TypeOf(Enrollment{}),
		reflect.TypeOf(BrokerAgent{}),
		reflect.TypeOf(PremiumBill{}),
		reflect.TypeOf(Claim{}),
		reflect.TypeOf(Authorization{}),
	)
}
