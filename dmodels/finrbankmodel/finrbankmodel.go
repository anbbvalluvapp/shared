package finrbankmodel

import (
	"time"
	"valluvapp/dmodels/coremodel"
	"valluvapp/shared"
)

const SCHEMA_NAME = "finrbank"
const MODULE_NAME = SCHEMA_NAME + shared.MODEL_SUFFIX

type OperationMode string
type Periodicity string
type CreditType string
type AccountType string
type AccountNumberType string
type SecuredType string
type TransactionType string
type TransactionCategoryType string

const (
	OpModeSingle   OperationMode = "SINGLE"
	OpModeEitherOr OperationMode = "EITHER_OR"
	OpModeJoint    OperationMode = "JOINT"

	AccountSavings        AccountType = "SAVINGS"
	AccountChecking       AccountType = "CHECKING"
	AccountTermDeposit    AccountType = "TERM_DEPOSIT"
	AccountCreditFacility AccountType = "CREDIT_FACILITY"

	PeriodDaily       Periodicity = "DAILY"
	PeriodWeekly      Periodicity = "WEEKLY"
	PeriodFortnightly Periodicity = "FORTNIGHTLY"
	PeriodMonthly     Periodicity = "MONTHLY"
	PeriodQuarterly   Periodicity = "QUARTERLY"
	PeriodSemiAnnual  Periodicity = "SEMI_ANNUAL"
	PeriodAnnual      Periodicity = "ANNUAL"
	PeriodMaturity    Periodicity = "MATURITY"

	CreditAuto       CreditType = "AUTO"
	CreditHousing    CreditType = "HOUSING"
	CreditPersonal   CreditType = "PERSONAL"
	CreditBusiness   CreditType = "BUSINESS"
	CreditEducation  CreditType = "EDUCATION"
	CreditMortgage   CreditType = "MORTGAGE"
	CreditCreditCard CreditType = "CREDIT_CARD"
	CreditChargeCard CreditType = "CHARGE_CARD"

	Unsecured SecuredType = "UNSECURED"
	Secured   SecuredType = "SECURED"

	CreditTransaction TransactionType = "CREDIT"
	DebitTransaction  TransactionType = "DEBIT"

	ReverseCategory    TransactionCategoryType = "REVERSE"
	NormalCategory     TransactionCategoryType = "NORMAL"
	AdjustmentCategory TransactionCategoryType = "ADJUSTMENT"
	ChequeCategory     TransactionCategoryType = "CHEQUE"
	PenaltyCategory    TransactionCategoryType = "PENALTY"
	InterestCategory   TransactionCategoryType = "INTEREST"
	FeeCategory        TransactionCategoryType = "FEE"
	TransferCategory   TransactionCategoryType = "TRANSFER"
	DepositCategory    TransactionCategoryType = "DEPOSIT"
	WithdrawalCategory TransactionCategoryType = "WITHDRAWAL"
)

// Customer uses WithAttachments for KYC instead of a separate entity
type Customer struct {
	coremodel.DeletableEntityWithEffective
	coremodel.WithAttachments
	coremodel.WithAddresses
	coremodel.Person
	_                     shared.HasOverrides   `type:"Person" fields:"FirstName:notnull|size:128,LastName:notnull|size:128"`
	shared.HasUnique       `unique:"CIF"`
	shared.HasDisplaySpec  `fields:"CIF,FirstName,LastName" format:"%s %s %s"`
	shared.HasSearchParams `fields:"CIF,LastName,FirstName,DateOfBirth,Email"`
	shared.HasOLAPSpec     `kind:"dimension" mdm_domain:"party" mdm_keys:"Email;CIF"`
	_                     shared.EntityComment `comment:"Customer master record bound to a unique CIF."`

	CIF      string     `attr:"cif,size:64" comment:"Unique Customer Information File reference identifier."`
	Email    string     `attr:"email,size:256" comment:"Primary contact email address of the customer."`
	Accounts []*Account `rel:"many_to_many,nullable" comment:"Associated bank accounts operated by this customer."`
}

// AccountPlan defines the overarching product rate strategy
type AccountPlan struct {
	coremodel.UpdatableEntityWithEffective
	_                     shared.EntityComment `comment:"A plan to which every customer's account is bound. Linked 1-to-1 with core.product for catalog lifecycle while owning bank-specific terms and rates."`
	shared.HasUnique       `unique:"Mnemonic;ProductId"`
	shared.HasDisplaySpec  `fields:"Mnemonic,PlanName" format:"%s %s"`
	shared.HasSearchParams `fields:"Mnemonic,PlanName,AccountType"`
	shared.HasOLAPSpec     `kind:"dimension" mdm_domain:"product" mdm_keys:"Mnemonic"`
	_                     shared.HasReadOnlyVirtual `fields:"Product.ProductCode, Product.LifecycleStatus"`

	Product           *coremodel.Product    `rel:"belongs_to,nullable" comment:"1-to-1 link to core.product governing catalog lifecycle"`
	Mnemonic          string                `attr:"mnemonic,size:32" comment:"Unique short code mnemonic identifying the account plan."`
	PlanName          string                `attr:"plan_name,size:128" olap:"dim" comment:"Descriptive name of the account product plan."`
	AccountType       *AccountType          `attr:"account_type,size:32,nullable" olap:"dim" comment:"Target account classification (SAVINGS, CHECKING, TERM_DEPOSIT, CREDIT_FACILITY)."`
	MinOpeningBalance float64               `attr:"min_opening_balance,precision:18;4" comment:"Minimum initial funding required to open an account under this plan."`
	MinimumBalance    float64               `attr:"minimum_balance,precision:18;4" comment:"Ongoing minimum average balance requirement."`
	PreClosable       bool                  `attr:"pre_closable" olap:"dim" comment:"True if the account can be closed before maturity; False otherwise."`
	PreClosePenalty   float64               `attr:"pre_close_penalty,precision:7;4" comment:"The penalty rate applied to the account balance if closed before maturity."`
	MinimumTermDays   uint16                `attr:"minimum_term_days" comment:"Minimum number of days the account must be held before closure without penalty."`
	MaximumTermDays   uint16                `attr:"maximum_term_days" comment:"Maximum holding period in days before mandatory renewal or closure."`
	MarketSegments    coremodel.JSON        `attr:"market_segments" olap:"ignore" comment:"JSON array of target market segments eligible for this plan."`
	Cumulative        Periodicity           `attr:"cumulative,size:32" olap:"dim" comment:"Periodicity for compounding or adding interest to the account balance."`
	Rates             []*InterestRateLedger `rel:"has_many,nullable" comment:"Historical and active interest rate ledger entries for this plan."`
	RateSheets        []*BankRateSheet      `rel:"has_many,nullable" comment:"Customer-tier, balance-slab, and periodic promotional rate sheets composing core.rate."`
}

type BankRateSheet struct {
	coremodel.DeletableEntityWithEffective
	shared.HasDisplaySpec `fields:"CustomerTier,RateScope,DiscountPct" format:"%s / %s (%.2f%% disc)"`
	shared.HasOLAPSpec    `kind:"dimension" mdm_domain:"rate"`
	_                     shared.HasReadOnlyVirtual `fields:"Plan.Mnemonic, Plan.PlanName, Rate.RateCode, Rate.RatePercent, Rate.UnitAmount"`
	_                     shared.EntityComment      `comment:"Composes effective-dated core.rate records with banking customer tiers, balance slabs, discounts, and special periodic rates."`

	Plan         *AccountPlan    `rel:"belongs_to,notnull" comment:"Parent account plan"`
	Rate         *coremodel.Rate `rel:"belongs_to,notnull" comment:"Effective-dated core rate primitive"`
	CustomerTier string          `attr:"customer_tier,size:32,notnull" olap:"dim" comment:"Customer segment tier: MASS, AFFLUENT, PRIVATE, CORPORATE, SENIOR_CITIZEN, MINOR"`
	MinBalance   float64         `attr:"min_balance,precision:18;4" comment:"Minimum balance threshold for this rate slab"`
	MaxBalance   *float64        `attr:"max_balance,precision:18;4,nullable" comment:"Optional maximum balance threshold"`
	TenorDays    *uint16         `attr:"tenor_days,nullable" comment:"Applicable term deposit or loan tenor in days"`
	DiscountPct  float64         `attr:"discount_pct,precision:5;2" comment:"Fee waiver or rate concession percentage for this tier"`
	MarginSpread float64         `attr:"margin_spread,precision:7;4" comment:"Spread adjustment over core rate percent"`
	RateScope    string          `attr:"rate_scope,size:24,notnull" olap:"dim" comment:"INTEREST_BASE, FEE, PENALTY, SPECIAL_PERIOD"`
}

// InterestRateLedger is an append-only ledger for rate changes over time
type InterestRateLedger struct {
	coremodel.EntityWithEffective
	shared.HasOLAPSpec `kind:"fact" event_date:"Since"`
	_                  shared.EntityComment `comment:"Ledger for interest rate changes over time for a given plan."`

	Plan         *AccountPlan `rel:"belongs_to" comment:"Parent account plan associated with this rate entry."`
	InterestRate float64      `attr:"interest_rate,precision:7;4" olap:"measure" comment:"Base interest rate percentage applied."`
	MarginRate   float64      `attr:"margin_rate,precision:7;4" olap:"measure" comment:"Additional margin or spread rate percentage added to base rate."`
}

type Nominee struct {
	coremodel.DeletableEntityWithEffective
	coremodel.WithAddresses
	coremodel.Person
	_                     shared.HasOverrides   `type:"Person" fields:"FirstName:notnull|size:128,LastName:notnull|size:128,DateOfBirth:notnull"`
	shared.HasDisplaySpec `fields:"FirstName,LastName" format:"%s %s"`
	shared.HasOLAPSpec    `kind:"dimension" mdm_domain:"sub_party" age_base:"DateOfBirth"`
	_                     shared.EntityComment `comment:"A nominee is a person designated to receive the benefits of an account in the event of the account holder's death."`

	Email        string   `attr:"email,size:256" comment:"Contact email address of the nominee."`
	PhoneNumber  string   `attr:"phone_number,size:32" comment:"Contact phone number of the nominee."`
	Relationship string   `attr:"relationship,size:64" olap:"dim" comment:"Relationship of the nominee to the account holder (e.g., SPOUSE, CHILD, PARENT)."`
	Account      *Account `rel:"belongs_to" comment:"Master account to which this nominee is designated."`
}

// Account relies on the Effective struct for its overall lifecycle
type Account struct {
	coremodel.DeletableEntityWithEffective
	_                     shared.EntityComment `comment:"Master account record. Details for specific account types are stored in linked extension tables."`
	shared.HasUnique       `unique:"AccountNumber"`
	shared.HasDisplaySpec  `fields:"AccountNumber,AccountType" format:"%s (%s)"`
	shared.HasSearchParams `fields:"AccountNumber,AccountType,BranchCode,Status,Plan.Mnemonic"`
	shared.HasOLAPSpec     `kind:"fact" event_date:"Since" status:"Status" scope_cols:"customer_state,branch_code"`

	AccountNumber    AccountNumberType `attr:"account_number,size:64" comment:"Unique identifier code assigned to the account."`
	BranchCode       string            `attr:"branch_code,size:32,nullable" olap:"dim" comment:"Home or servicing branch code where the account is domiciled."`
	RoutingCode      *string           `attr:"routing_code,size:32,nullable" olap:"dim" comment:"Interbank routing identifier for the account (IFSC, ABA routing number, SWIFT BIC, or Sort Code)."`
	AccountType      AccountType       `attr:"account_type,size:32" olap:"dim" comment:"Classification type of account (SAVINGS, CHECKING, TERM_DEPOSIT, CREDIT_FACILITY)."`
	Status           string            `attr:"status,size:24,nullable" olap:"status" comment:"Account lifecycle status: PENDING_KYC, ACTIVE, FROZEN, DORMANT, CLOSED."`
	Currency         string            `attr:"currency,size:3,nullable" olap:"dim" comment:"ISO 4217 account currency code."`
	CurrentBalance   float64           `attr:"current_balance,precision:18;4" olap:"measure" comment:"Present net balance in the account base currency."`
	AvailableBalance float64           `attr:"available_balance,precision:18;4" olap:"measure" comment:"Balance available for immediate withdrawal."`
	HoldBalance      float64           `attr:"hold_balance,precision:18;4" olap:"measure" comment:"Amount currently earmarked or on hold."`
	OperationMode    OperationMode     `attr:"operation_mode,size:32" olap:"dim" comment:"Operating mandate rules (SINGLE, EITHER_OR, JOINT)."`
	Plan             *AccountPlan      `rel:"belongs_to" comment:"Account plan defining rate structures, terms, and conditions."`
	AppliedRateSheet *BankRateSheet    `rel:"belongs_to,nullable" comment:"Active tier or promotional rate sheet assigned to this account."`
	Instructions     string            `attr:"instructions,nullable,size:512" olap:"ignore" comment:"Special operational instructions for the account, if any."`
	Nominees         []*Nominee        `rel:"has_many,nullable" comment:"Designated beneficiaries assigned to receive account proceeds upon death."`
	IsMinor          bool              `attr:"is_minor" olap:"dim" comment:"True if the primary account holder is a minor; False otherwise."`
}

// SavingsDetail holds specific properties for Savings accounts
type SavingsDetail struct {
	coremodel.UpdatableEntityWithEffective
	shared.HasOLAPSpec `kind:"fact" event_date:"Since"`
	_                  shared.EntityComment `comment:"Extended attributes specific to savings accounts."`

	Account        *Account `rel:"belongs_to" comment:"Master account reference. Primary key accessed via Account.Id."`
	OpeningBalance float64  `attr:"opening_balance,precision:18;4" olap:"measure" comment:"Initial balance deposited when the savings account was established."`
}

// DepositDetail uses Till for planned maturity and ClosedOn for early closures
type DepositDetail struct {
	coremodel.UpdatableEntityWithEffective
	shared.HasOLAPSpec `kind:"fact" event_date:"Since" scope_cols:"customer_state,account_branch_code"`
	_                  shared.EntityComment `comment:"Extended attributes specific to term deposit accounts."`

	Account                *Account     `rel:"belongs_to" comment:"Master account reference. Primary key accessed via Account.Id."`
	PrincipalAmount        float64      `attr:"principal_amount,precision:18;4" olap:"measure" comment:"Initial principal amount locked in the term deposit."`
	ExpectedMaturityAmount float64      `attr:"expected_maturity_amount,precision:18;4" olap:"measure" comment:"Calculated total payout amount due at scheduled maturity date."`
	ClosedOn               *time.Time   `attr:"closed_on,nullable" olap:"date_dim" comment:"Set if closed early with penalty."`
	ClosureReason          string       `attr:"closure_reason,nullable,size:256" olap:"dim" comment:"Reason for early closure if applicable."`
	ClosurePlan            *AccountPlan `rel:"belongs_to" comment:"The plan under which the account was closed early, if applicable."`
	PartialWithdrawable    bool         `attr:"partial_withdrawable" olap:"dim" comment:"True if partial withdrawals are allowed; False otherwise."`
}

// CreditDetail holds specific properties for Credit facilities
type CreditDetail struct {
	coremodel.UpdatableEntityWithEffective
	shared.HasOLAPSpec `kind:"fact" event_date:"Since" scope_cols:"customer_state,account_branch_code"`
	_                  shared.EntityComment `comment:"Extended attributes specific to credit and loan facilities."`

	Account         *Account             `rel:"belongs_to" comment:"Master account reference. Primary key accessed via Account.Id."`
	FacilityType    CreditType           `attr:"facility_type,size:32" olap:"dim" comment:"Type of credit facility (AUTO, HOUSING, PERSONAL, etc.)."`
	SecuredType     SecuredType          `attr:"secured_type,size:32" olap:"dim" comment:"Indicates if credit is SECURED by collateral or UNSECURED."`
	LimitAmount     float64              `attr:"limit_amount,precision:18;4" olap:"measure" comment:"Maximum credit limit or sanctioned loan amount."`
	CollateralItems []*Collateral        `rel:"has_many,nullable" comment:"Pledged assets securing this credit facility."`
	Schedules       []*RepaymentSchedule `rel:"has_many,nullable" comment:"Amortized repayment installments for this credit facility."`
}

type RepaymentSchedule struct {
	coremodel.UpdatableEntity
	shared.HasOLAPSpec `kind:"fact" event_date:"DueDate" status:"Status" scope_cols:"customer_state,account_branch_code"`
	_                  shared.HasReadOnlyVirtual `fields:"CreditDetail.FacilityType"`
	_                  shared.EntityComment      `comment:"Tracks scheduled principal, interest, and fee installments for a credit facility."`

	CreditDetail  *CreditDetail `rel:"belongs_to,notnull" comment:"Parent credit facility"`
	InstallmentNo uint16        `attr:"installment_no,notnull" comment:"Sequential installment number"`
	DueDate       time.Time     `attr:"due_date,notnull" olap:"event_date" comment:"Scheduled installment due date"`
	PrincipalDue  float64       `attr:"principal_due,precision:18;4" olap:"measure" comment:"Principal component due"`
	InterestDue   float64       `attr:"interest_due,precision:18;4" olap:"measure" comment:"Interest component due"`
	FeeDue        float64       `attr:"fee_due,precision:18;4" olap:"measure" comment:"Fee or charge component due"`
	PaidAmount    float64       `attr:"paid_amount,precision:18;4" olap:"measure" comment:"Total amount paid toward this installment"`
	PaidDate      *time.Time    `attr:"paid_date,nullable" olap:"date_dim" comment:"Date installment was settled"`
	Status        string        `attr:"status,size:24,notnull" olap:"status" comment:"DUE, PARTIAL, PAID, OVERDUE, WAIVED"`
}

// Collateral embeds WithAttachments to handle valuation/ownership docs
type Collateral struct {
	coremodel.UpdatableEntityWithEffective
	coremodel.WithAttachments
	shared.HasOLAPSpec `kind:"fact" event_date:"Since" scope_cols:"customer_state,account_branch_code"`
	_                  shared.EntityComment `comment:"Assets pledged as security for a credit facility."`

	CreditDetail   *CreditDetail `rel:"belongs_to" comment:"Associated credit account facility secured by this collateral."`
	CollateralType string        `attr:"collateral_type,size:64" olap:"dim" comment:"Classification of collateral asset (GOLD, PROPERTY, BEARER_BOND, etc.)."`
	AssessedValue  float64       `attr:"assessed_value,precision:18;4" olap:"measure" comment:"Verified valuation amount of the pledged asset."`
}

// TransactionLedger links directly to the master Account table
type TransactionLedger struct {
	coremodel.EntityWithEffective
	shared.HasSearchParams `fields:"TransactionDate,TxnType,TxnCategory,Amount,Account.AccountNumber"`
	shared.HasOLAPSpec     `kind:"fact" event_date:"TransactionDate" scope_cols:"customer_state,account_branch_code"`
	_                  shared.EntityComment `comment:"Immutable, append-only ledger for all financial movements linked to an Account."`

	Account         *Account                `rel:"belongs_to" comment:"Master account impacted by this transaction. Access PK via Account.Id."`
	TxnType         TransactionType         `attr:"txn_type,size:16" olap:"dim" comment:"Transaction direction (CREDIT or DEBIT)."`
	TxnCategory     TransactionCategoryType `attr:"txn_category,size:32" olap:"dim" comment:"Functional category of transaction (INTEREST, PENALTY, CHEQUE, FEE, etc.)."`
	Amount          float64                 `attr:"amount,precision:18;4" olap:"measure" comment:"Monetary value of the transaction."`
	TransactionDate time.Time               `attr:"transaction_date" olap:"event_date" comment:"System timestamp when transaction was recorded."`
	RefTxnID        *uint64                 `attr:"ref_txn_id,nullable" comment:"Reference pointer to original transaction ID for reversals or adjustments."`
	IncomingDetails string                  `attr:"incoming_details,nullable,size:256" olap:"ignore" comment:"External payment channel or counterparty details."`
	Narration       string                  `attr:"narration,nullable,size:256" olap:"ignore" comment:"Short summary description of the transaction."`
	Details         string                  `attr:"details,nullable,size:512" olap:"ignore" comment:"Comprehensive transaction payload details or audit remarks."`
	RewardPoints    uint32                  `attr:"reward_points" comment:"Reward points earned (positive) or redeemed (negative)."`
	Meta            coremodel.JSON          `attr:"meta" olap:"ignore" comment:"JSON metadata object for custom fields not captured in standard attributes."`
}
