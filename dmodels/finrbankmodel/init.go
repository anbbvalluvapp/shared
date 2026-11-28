package finrbankmodel

import (
	"reflect"
	"valluvapp/shared"
)

func init() {
	shared.RegisterModelTypes(
		MODULE_NAME,
		reflect.TypeOf(Customer{}),
		reflect.TypeOf(AccountPlan{}),
		reflect.TypeOf(BankRateSheet{}),
		reflect.TypeOf(InterestRateLedger{}),
		reflect.TypeOf(Account{}),
		reflect.TypeOf(Nominee{}),
		reflect.TypeOf(SavingsDetail{}),
		reflect.TypeOf(DepositDetail{}),
		reflect.TypeOf(CreditDetail{}),
		reflect.TypeOf(RepaymentSchedule{}),
		reflect.TypeOf(Collateral{}),
		reflect.TypeOf(TransactionLedger{}),
	)
}
