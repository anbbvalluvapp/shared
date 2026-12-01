package hcpayermodel

import (
	"time"
	"valluvapp/dmodels/coremodel"
	"valluvapp/shared"
)

const SCHEMA_NAME = "hcpayer"

const MODULE_NAME = SCHEMA_NAME + shared.MODEL_SUFFIX

const (
	BillingUpfrontFull = "UPFRONT_FULL"
	BillingAnnual      = "ANNUAL"
	BillingHalfYearly  = "HALF_YEARLY"
	BillingSemiAnnual  = "SEMI_ANNUAL"
	BillingQuarterly   = "QUARTERLY"
	BillingMonthly     = "MONTHLY"
)

type Subscriber struct {
	//start hydrate_depth_crud_fixes
	coremodel.DeletableEntityWithEffective
	coremodel.WithAttachments
	coremodel.WithAddresses
	coremodel.Person
	_ shared.HasOverrides `type:"Person" fields:"FirstName:notnull,LastName:notnull,DateOfBirth:notnull"`
	//end hydrate_depth_crud_fixes
	shared.HasUnique       `unique:"MemberNumber"`
	shared.HasDisplaySpec  `fields:"MemberNumber,FirstName,LastName" format:"%s %s %s"`
	shared.HasSearchParams `fields:"MemberNumber,LastName,FirstName,DateOfBirth,IdValue"`
	shared.HasOLAPSpec     `kind:"dimension" mdm_domain:"party" mdm_keys:"IdType,IdValue;Email;MemberNumber" age_base:"DateOfBirth" mdm_xref:"payer_member:MemberNumber"`
	_                     shared.EntityComment `comment:"Represents the primary member or policyholder holding the healthcare coverage account."`

	MemberNumber string  `attr:"member_num,size:32" comment:"Unique insurance membership tracking number assigned to the subscriber."`
	IdType       string  `attr:"id_type,size:11" olap:"dim" comment:"Type of government or official identification document (e.g., SSN, TIN)."`
	IdValue      string  `attr:"id_value,size:11" comment:"The alphanumeric value of the primary identification document."`
	Email        *string `attr:"email,nullable,size:255" comment:"Primary email address used for digital notices and billing correspondence."` // Nullable optional field

	Dependents  []*Dependent  `rel:"has_many,nullable"`
	Enrollments []*Enrollment `rel:"has_many,nullable"`
}

type Enrollment struct {
	coremodel.UpdatableEntityWithEffective
	shared.HasSearchParams `fields:"CertificateNumber,Status,Subscriber.MemberNumber,Policy.PolicyNumber"`
	shared.HasOLAPSpec     `kind:"fact" event_date:"Since" period_kind:"range" status:"Status" scope_cols:"subscriber_state"`
	_                  shared.EntityComment      `comment:"An enrollment for a particular time period (e.g., 1-year policy cover) linked to a specific policy and subscriber."`
	_                  shared.HasReadOnlyVirtual `fields:"Policy.PolicyNumber, Policy.PlanName, RateSheet.CustomerTier, Broker.AgentCode, Broker.AgencyName"`

	CertificateNumber *string             `attr:"certificate_num,size:64,nullable" comment:"Unique policy enrollment certificate number"`
	Status            string              `attr:"status,size:24,nullable" olap:"status" comment:"Enrollment lifecycle status: QUOTED, ACTIVE, GRACE, LAPSED, EXPIRED, CANCELLED"`
	PremiumAmount     float64             `attr:"premium_amount,precision:12;2" olap:"measure" comment:"Effective policy premium amount for this enrollment term"`
	BillingFrequency  string              `attr:"billing_frequency,size:24,nullable" olap:"dim" comment:"Premium billing cadence: UPFRONT_FULL, ANNUAL, HALF_YEARLY, SEMI_ANNUAL, QUARTERLY, MONTHLY"`
	RenewalOf         *Enrollment         `rel:"belongs_to,nullable" comment:"Prior enrollment term from which this policy was renewed"`
	RateSheet         *PolicyRateSheet    `rel:"belongs_to,nullable" comment:"Policy rate sheet applied when pricing this enrollment"`
	Broker            *BrokerAgent        `rel:"belongs_to,nullable" comment:"Optional licensed insurance agent or broker attached to this enrollment (applicable in agent-driven geos)"`
	CommissionPct     *float64            `attr:"commission_pct,precision:5;2,nullable" olap:"measure" comment:"Effective commission percentage applied on this enrollment when attached to a broker/agent"`
	CommissionAmount  *float64            `attr:"commission_amount,precision:12;2,nullable" olap:"measure" comment:"Total calculated or accrued commission amount for the enrollment term"`
	Subscriber        Subscriber          `rel:"belongs_to"`
	Policy            Policy              `rel:"belongs_to"`
	Members           []*EnrollmentMember `rel:"has_many,nullable" comment:"Covered subscriber and dependents within this enrollment term"`
	PremiumBills      []*PremiumBill      `rel:"has_many,nullable" comment:"Periodic premium billing invoices, payment receipts, and applied agent commissions"`
}

type BrokerAgent struct {
	coremodel.DeletableEntityWithEffective
	coremodel.WithAttachments
	coremodel.WithAddresses
	coremodel.Person
	_                     shared.HasOverrides   `type:"Person" fields:"FirstName:notnull,LastName:notnull"`
	shared.HasUnique       `unique:"AgentCode"`
	shared.HasDisplaySpec  `fields:"AgentCode,FirstName,LastName,AgencyName" format:"[%s] %s %s (%s)"`
	shared.HasSearchParams `fields:"AgentCode,AgencyName,LastName,Status,Channel"`
	shared.HasOLAPSpec     `kind:"dimension" mdm_domain:"sub_party" mdm_keys:"AgentCode;LicenseNumber"`
	_                     shared.EntityComment `comment:"Licensed insurance agent, broker, or distribution intermediary eligible to originate enrollments and earn commissions."`

	AgentCode            string        `attr:"agent_code,size:32,notnull" comment:"Unique broker or agent code within the tenant"`
	AgencyName           *string       `attr:"agency_name,size:150,nullable" olap:"dim" comment:"Brokerage firm, corporate agency, or bancassurance partner name"`
	Channel              string        `attr:"channel,size:32,notnull" olap:"dim" comment:"Distribution channel: INDIVIDUAL_AGENT, BROKER, BANCASSURANCE, CORPORATE_AGENT, DIRECT"`
	LicenseNumber        *string       `attr:"license_number,size:64,nullable" olap:"dim" comment:"Regulatory license or registration number (e.g., IRDAI / NPN)"`
	TaxIdentifier        *string       `attr:"tax_id,size:32,nullable" comment:"Tax identification number for commission withholding (e.g., PAN / EIN)"`
	Email                *string       `attr:"email,size:255,nullable" comment:"Primary agent contact email"`
	Phone                *string       `attr:"phone,size:32,nullable" comment:"Primary agent contact phone"`
	DefaultCommissionPct float64       `attr:"default_commission_pct,precision:5;2" olap:"measure" comment:"Standard commission percentage for new business or renewals"`
	Status               string        `attr:"status,size:24,notnull" olap:"status" comment:"Agent lifecycle status: ACTIVE, SUSPENDED, TERMINATED"`
	Enrollments          []*Enrollment `rel:"has_many,nullable" comment:"Policy enrollments originated or serviced by this agent"`
}

type PremiumBill struct {
	coremodel.UpdatableEntity
	coremodel.WithAttachments
	shared.HasUnique       `unique:"BillNumber"`
	shared.HasDisplaySpec  `fields:"BillNumber,Status,NetAmount,PaidAmount" format:"%s [%s] Net:%.2f Paid:%.2f"`
	shared.HasSearchParams `fields:"BillNumber,BillDate,Status,Subscriber.MemberNumber,Policy.PolicyNumber"`
	shared.HasOLAPSpec     `kind:"fact" event_date:"BillDate" status:"Status" scope_cols:"subscriber_state,broker_state"`
	_                     shared.HasReadOnlyVirtual `fields:"Enrollment.CertificateNumber, Subscriber.MemberNumber, Policy.PolicyNumber, Broker.AgentCode"`
	_                     shared.EntityComment      `comment:"Tracks periodic policy premium billing invoices, member premium payments, and broker commission calculations."`

	BillNumber       string       `attr:"bill_num,size:64,notnull" comment:"Unique premium invoice or receipt reference number"`
	InstallmentNo    uint16       `attr:"installment_no,notnull" comment:"Sequential billing installment number within the enrollment term (1..N)"`
	BillDate         time.Time    `attr:"bill_date,notnull" olap:"event_date" comment:"Date the premium invoice was issued"`
	DueDate          time.Time    `attr:"due_date,notnull" olap:"date_dim" comment:"Due date for premium payment before grace period"`
	PeriodFrom       time.Time    `attr:"period_from,notnull" olap:"date_dim" comment:"Coverage sub-period start date covered by this bill"`
	PeriodTo         time.Time    `attr:"period_to,notnull" olap:"date_dim" comment:"Coverage sub-period end date covered by this bill"`
	Currency         string       `attr:"currency,size:3,nullable" olap:"dim" comment:"ISO 4217 billing currency code (e.g., INR, USD)"`
	BasePremium      float64      `attr:"base_premium,precision:12;2" olap:"measure" comment:"Gross installment premium before tax and discounts"`
	TaxAmount        float64      `attr:"tax_amount,precision:12;2" olap:"measure" comment:"Applicable indirect tax or GST amount on the premium"`
	DiscountAmount   float64      `attr:"discount_amount,precision:12;2" olap:"measure" comment:"Wellness, tier, or online payment discount applied"`
	NetAmount        float64      `attr:"net_amount,precision:12;2" olap:"measure" comment:"Total payable amount due from the subscriber (BasePremium + TaxAmount - DiscountAmount)"`
	PaidAmount       float64      `attr:"paid_amount,precision:12;2" olap:"measure" comment:"Actual premium amount collected against this bill"`
	PaidDate         *time.Time   `attr:"paid_date,nullable" olap:"date_dim" comment:"Date when the premium payment was settled"`
	PaymentMethod    *string      `attr:"payment_method,size:32,nullable" olap:"dim" comment:"Payment instrument: UPI, NEFT, NACH, CARD, ACH, CHEQUE, CASH"`
	PaymentRef       *string      `attr:"payment_ref,size:64,nullable" comment:"External payment gateway or bank transaction reference"`
	Status           string       `attr:"status,size:24,notnull" olap:"status" comment:"Billing status: ISSUED, PAID, PARTIAL, OVERDUE, GRACE, WAIVED, CANCELLED"`
	Broker           *BrokerAgent `rel:"belongs_to,nullable" comment:"Optional broker or agent credited with commission on this premium bill"`
	CommissionPct    float64      `attr:"commission_pct,precision:5;2" olap:"measure" comment:"Commission percentage applied on the base premium (0 when direct / non-agent geo)"`
	CommissionAmount float64      `attr:"commission_amount,precision:12;2" olap:"measure" comment:"Calculated broker commission amount for this installment"`
	CommissionStatus string       `attr:"commission_status,size:24,nullable" olap:"dim" comment:"Commission settlement lifecycle: NOT_APPLICABLE, ACCRUED, PAYABLE, PAID, CLAWBACK"`
	Enrollment       *Enrollment  `rel:"belongs_to,notnull" comment:"Parent enrollment term being billed"`
	Subscriber       Subscriber   `rel:"belongs_to" comment:"Billed primary subscriber"`
	Policy           Policy       `rel:"belongs_to" comment:"Underlying healthcare policy"`
}

type EnrollmentMember struct {
	coremodel.DeletableEntityWithEffective
	shared.HasOLAPSpec `kind:"fact" event_date:"Since" period_kind:"range" scope_cols:"subscriber_state"`
	_                  shared.EntityComment      `comment:"Associates a covered subscriber or dependent with an active enrollment term."`
	_                  shared.HasReadOnlyVirtual `fields:"Enrollment.CertificateNumber, Dependent.FirstName, Dependent.LastName"`

	Enrollment *Enrollment `rel:"belongs_to,notnull" comment:"Parent enrollment record"`
	Dependent  *Dependent  `rel:"belongs_to,nullable" comment:"Covered dependent (null indicates the primary subscriber)"`
	MemberRole string      `attr:"member_role,size:24,notnull" olap:"dim" comment:"Member role under the policy: PRIMARY, SPOUSE, CHILD, PARENT"`
}

type Dependent struct {
	//start hydrate_depth_crud_fixes
	coremodel.DeletableEntityWithEffective
	coremodel.WithAttachments
	coremodel.WithAddresses
	coremodel.Person
	_ shared.HasOverrides `type:"Person" fields:"FirstName:notnull,LastName:notnull,DateOfBirth:notnull"`
	//end hydrate_depth_crud_fixes
	shared.HasUnique       `unique:"DependentNumber"`
	shared.HasDisplaySpec  `fields:"DependentNumber,FirstName,LastName" format:"%s %s %s"`
	shared.HasSearchParams `fields:"DependentNumber,LastName,FirstName,DateOfBirth,Subscriber.MemberNumber"`
	shared.HasOLAPSpec     `kind:"dimension" mdm_domain:"sub_party" mdm_keys:"DependentNumber" age_base:"DateOfBirth"`
	_                     shared.EntityComment `comment:"Represents a family member or dependent covered under the primary subscriber's healthcare policy."`

	DependentNumber string `attr:"dependent_id,size:32" comment:"Unique identifier for the dependent"`
	Relationship    string `attr:"relationship,size:20" olap:"dim" comment:"Relationship type relative to the subscriber, such as SPOUSE or CHILD."` // e.g., "SPOUSE", "CHILD"

	Subscriber     Subscriber       `rel:"belongs_to"`
	Claims         []*Claim         `rel:"has_many,nullable"`
	Authorizations []*Authorization `rel:"has_many,nullable"`
}

type Claim struct {
	coremodel.UpdatableEntity
	coremodel.WithAttachments
	shared.HasUnique       `unique:"ClaimNumber"`
	shared.HasSearchParams `fields:"ClaimNumber,ServiceDate,Status,Subscriber.MemberNumber,Dependent.DependentNumber"`
	shared.HasOLAPSpec     `kind:"fact" event_date:"ServiceDate" status:"Status" scope_cols:"service_state,dependent_state,subscriber_state"`
	_                  shared.EntityComment `comment:"Tracks medical billing and financial payment claims submitted for services rendered to subscribers or dependents."`

	ClaimNumber        string         `attr:"claim_num,size:64" comment:"Unique reference number identifying the specific medical insurance claim."`
	ServiceDate        time.Time      `attr:"service_date" olap:"event_date" comment:"The actual calendar date when the medical service or procedure was performed."`
	TotalAmount        float64        `attr:"total_amount,precision:12;2" olap:"measure" comment:"The total billed monetary amount for the medical services provided."`
	AllowedAmount      float64        `attr:"allowed_amount,precision:12;2" olap:"measure" comment:"Total eligible amount allowed under policy terms."`
	DeductibleApplied  float64        `attr:"deductible_applied,precision:12;2" olap:"measure" comment:"Portion applied toward annual deductible."`
	CopayApplied       float64        `attr:"copay_applied,precision:12;2" olap:"measure" comment:"Fixed copayment responsibility."`
	CoinsuranceApplied float64        `attr:"coinsurance_applied,precision:12;2" olap:"measure" comment:"Coinsurance responsibility split."`
	PaidAmount         float64        `attr:"paid_amount,precision:12;2" olap:"measure" comment:"The total amount actually adjudicated and paid out by the payer."`
	Status             string         `attr:"status,size:30" olap:"status" comment:"Current processing lifecycle status of the claim (e.g., SUBMITTED, ADJUDICATED, PAID)."` // e.g., "SUBMITTED", "ADJUDICATED", "PAID"
	DiagnosisCode      string         `attr:"icd10_code,size:10" olap:"dim" comment:"Standard ICD-10 medical diagnostic code describing the illness or injury."`
	ProviderName           *string        `attr:"provider_name,size:150,nullable" olap:"dim" comment:"Rendering hospital or clinic name."`
	ProviderNPI            *string        `attr:"provider_npi,size:32,nullable" olap:"dim" comment:"Rendering or billing provider identifier (e.g., NPI, ROHINI, or facility registration ID)."`
	ProviderTaxId          *string        `attr:"provider_tax_id,size:32,nullable" comment:"Billing provider tax identification number (e.g., TIN, EIN, PAN)."`
	ProviderSpecialty      *string        `attr:"provider_specialty,size:64,nullable" olap:"dim" comment:"Rendering provider clinical specialty or taxonomy code."`
	FacilityTypeCode       *string        `attr:"facility_type_code,size:16,nullable" olap:"dim" comment:"Place of service or facility type code (e.g., CMS POS 11=Office, 21=Inpatient, 23=ER)."`
	ReferringPhysicianName *string        `attr:"referring_physician_name,size:150,nullable" olap:"dim" comment:"Full name of the referring physician."`
	ReferringPhysicianNPI  *string        `attr:"referring_physician_npi,size:32,nullable" comment:"National or regulatory registration identifier (NPI/license) of the referring physician."`
	AttendingPhysicianName *string        `attr:"attending_physician_name,size:150,nullable" olap:"dim" comment:"Full name of the attending or rendering physician."`
	AttendingPhysicianNPI  *string        `attr:"attending_physician_npi,size:32,nullable" comment:"National or regulatory registration identifier (NPI/license) of the attending physician."`
	ServiceState           string         `attr:"service_state,size:32,nullable" olap:"dim" comment:"State, province, or region code where the medical service was rendered by the provider (e.g., AL, TN, DEL)."`
	Enrollment         *Enrollment    `rel:"belongs_to,nullable" comment:"Policy enrollment term under which this claim is evaluated."`
	Authorization      *Authorization `rel:"belongs_to,nullable" comment:"Prior authorization backing this claim, if required."`
	Subscriber         Subscriber     `rel:"belongs_to"`
	Dependent          Dependent      `rel:"belongs_to"`
	Lines              []*ClaimLine   `rel:"has_many,nullable" comment:"Itemized service lines adjudicated under this claim."`
}

type ClaimLine struct {
	coremodel.UpdatableEntity
	shared.HasOLAPSpec `kind:"fact" status:"LineStatus" scope_cols:"claim_service_state,dependent_state,subscriber_state"`
	_                  shared.EntityComment      `comment:"Itemized line within a claim adjudicated against a specific policy benefit."`
	_                  shared.HasReadOnlyVirtual `fields:"Claim.ClaimNumber, Benefit.BenefitCode, Benefit.BenefitName"`

	Claim         *Claim         `rel:"belongs_to,notnull" comment:"Parent claim"`
	Benefit       *PolicyBenefit `rel:"belongs_to,nullable" comment:"Matched policy benefit rule"`
	ProcedureCode string         `attr:"procedure_code,size:24,notnull" olap:"dim" comment:"Standard procedure/billing code (CPT/HCPCS)"`
	Description   string         `attr:"description,size:255,nullable" olap:"ignore" comment:"Line item description"`
	Quantity      float64        `attr:"quantity,precision:10;2" olap:"measure" comment:"Service units"`
	BilledAmount  float64        `attr:"billed_amount,precision:12;2" olap:"measure" comment:"Billed line charge"`
	AllowedAmount float64        `attr:"allowed_amount,precision:12;2" olap:"measure" comment:"Allowed line amount"`
	PaidAmount    float64        `attr:"paid_amount,precision:12;2" olap:"measure" comment:"Adjudicated payout for this line"`
	LineStatus    string         `attr:"line_status,size:24,notnull" olap:"status" comment:"Line adjudication status: SUBMITTED, APPROVED, PARTIAL, DENIED"`
}

type Authorization struct {
	coremodel.UpdatableEntity
	coremodel.WithAttachments
	shared.HasUnique       `unique:"AuthNumber"`
	shared.HasSearchParams `fields:"AuthNumber,ProcedureCode,Status,Subscriber.MemberNumber,Dependent.DependentNumber"`
	shared.HasOLAPSpec     `kind:"fact" event_date:"ApprovedDate" status:"Status" scope_cols:"dependent_state,subscriber_state"`
	_                  shared.EntityComment `comment:"Manages prior authorization requests and approvals required for specific medical treatments or procedures."`

	AuthNumber     string             `attr:"auth_num,size:64" comment:"Unique reference identifier assigned to the prior authorization request."`
	ProcedureCode  string             `attr:"cpt_code,size:10" olap:"dim" comment:"Standard CPT medical code specifying the authorized medical procedure or service."`
	Status         string             `attr:"status,size:20" olap:"status" comment:"Current evaluation state of the request (e.g., PENDING, APPROVED, DENIED)."` // e.g., "PENDING", "APPROVED", "DENIED"
	ApprovedDate   *time.Time         `attr:"approved_at,nullable" olap:"event_date" comment:"Timestamp indicating exactly when the authorization was formally approved."`
	ExpiryDate     *time.Time         `attr:"expires_at,nullable" olap:"date_dim" comment:"Date after which the prior authorization approval becomes void."`
	RequestedUnits *int               `attr:"requested_units,nullable" comment:"Requested service units or days"`
	ApprovedUnits  *int               `attr:"approved_units,nullable" comment:"Approved service units or days"`
	EstimatedCost  *float64           `attr:"estimated_cost,precision:12;2,nullable" olap:"measure" comment:"Estimated clinical cost submitted for pre-auth"`
	ApprovedAmount *float64           `attr:"approved_amount,precision:12;2,nullable" olap:"measure" comment:"Maximum pre-authorized payer liability"`
	Enrollment     *Enrollment        `rel:"belongs_to,nullable" comment:"Active policy enrollment term"`
	Product        *coremodel.Product `rel:"belongs_to,nullable" comment:"Optional core product reference for the covered plan"`
	Subscriber     Subscriber         `rel:"belongs_to"`
	Dependent      Dependent          `rel:"belongs_to"`
}

type Policy struct {
	coremodel.DeletableEntityWithEffective
	shared.HasUnique       `unique:"PolicyNumber;ProductId"`
	shared.HasDisplaySpec  `fields:"PolicyNumber,PlanName" format:"%s %s"`
	shared.HasSearchParams `fields:"PolicyNumber,PlanName,PlanTier,PolicyGroupNo"`
	shared.HasOLAPSpec     `kind:"dimension" mdm_domain:"product" mdm_keys:"PolicyNumber"`
	_                     shared.HasReadOnlyVirtual `fields:"Product.ProductCode, Product.LifecycleStatus"`
	_                     shared.EntityComment      `comment:"Defines the terms, group contracts, cost-sharing limits, and parameters of healthcare coverage plans."`

	Product           *coremodel.Product `rel:"belongs_to,nullable" comment:"1-to-1 link to core.product governing catalog lifecycle"`
	PolicyNumber      string             `attr:"policy_num,size:64" comment:"Unique identifier for the policy."`
	PolicyGroupNo     string             `attr:"group_num,size:64" olap:"dim" comment:"The employer group or master contract number associated with the policy."`
	PlanName          string             `attr:"plan_name,size:150" olap:"dim" comment:"Descriptive marketing or administrative name of the insurance plan."`
	PlanTier          string             `attr:"plan_tier,size:32,nullable" olap:"dim" comment:"Plan tier (e.g., BRONZE, SILVER, GOLD, PLATINUM)"`
	CoverageScope     string             `attr:"coverage_scope,size:32,nullable" olap:"dim" comment:"Coverage scope: INDIVIDUAL, FAMILY_FLOATER, GROUP"`
	TermDays          uint16             `attr:"term_days" comment:"Standard policy coverage duration in days (e.g., 365 for 1-year cover)"`
	WaitingPeriodDays uint16             `attr:"waiting_period_days" comment:"Initial waiting period in days"`
	MaxDeductible     float64            `attr:"max_deductible,precision:10;2" comment:"The maximum annual out-of-pocket deductible amount required by the policy."`
	Coinsurance       float64            `attr:"coinsurance_pct,precision:5;2" comment:"The coinsurance percentage share split between the member and the plan."`
	AnnualLimit       float64            `attr:"annual_limit,precision:14;2" comment:"Maximum annual aggregate payout limit"`
	OutOfPocketMax    float64            `attr:"out_of_pocket_max,precision:12;2" comment:"Maximum annual member out-of-pocket responsibility"`
	Benefits          []*PolicyBenefit   `rel:"has_many,nullable" comment:"Covered clinical benefits, sub-limits, and cost-sharing rules"`
	RateSheets        []*PolicyRateSheet `rel:"has_many,nullable" comment:"Tiered and periodic premium rate schedules referencing core.rate"`
}

type PolicyBenefit struct {
	coremodel.DeletableEntityWithEffective
	shared.HasUnique      `unique:"PolicyId,BenefitCode"`
	shared.HasDisplaySpec `fields:"BenefitCode,BenefitName" format:"[%s] %s"`
	shared.HasOLAPSpec    `kind:"dimension"`
	_                     shared.HasReadOnlyVirtual `fields:"Policy.PolicyNumber, Policy.PlanName"`
	_                     shared.EntityComment      `comment:"Defines covered benefit categories, sub-limits, copays, and prior-auth requirements under a Policy."`

	Policy          *Policy  `rel:"belongs_to,notnull" comment:"Parent healthcare policy"`
	BenefitCode     string   `attr:"benefit_code,size:32,notnull" comment:"Unique benefit code within the policy"`
	BenefitName     string   `attr:"benefit_name,size:150,notnull" olap:"dim" comment:"Human-readable benefit name"`
	Category        string   `attr:"category,size:32,notnull" olap:"dim" comment:"Benefit category: INPATIENT, OUTPATIENT, SURGERY, MATERNITY, DIAGNOSTICS, PHARMACY, DENTAL"`
	SubLimit        *float64 `attr:"sub_limit,precision:12;2,nullable" comment:"Maximum payout sub-limit for this benefit"`
	CopayAmount     *float64 `attr:"copay_amount,precision:10;2,nullable" comment:"Fixed copayment per visit or claim"`
	CoinsurancePct  *float64 `attr:"coinsurance_pct,precision:5;2,nullable" comment:"Override coinsurance percentage for this benefit"`
	RequiresPreAuth bool     `attr:"requires_pre_auth" olap:"dim" comment:"True if prior authorization is mandatory"`
	MaxUnitsPerTerm *int     `attr:"max_units_per_term,nullable" comment:"Optional visit or day cap per policy term"`
}

type PolicyRateSheet struct {
	coremodel.DeletableEntityWithEffective
	shared.HasDisplaySpec `fields:"CustomerTier,CoverageScope,RateScope" format:"%s / %s (%s)"`
	shared.HasOLAPSpec    `kind:"dimension" mdm_domain:"rate"`
	_                     shared.HasReadOnlyVirtual `fields:"Policy.PolicyNumber, Rate.RateCode, Rate.Currency, Rate.UnitAmount"`
	_                     shared.EntityComment      `comment:"Composes effective-dated core.rate records with payer rating dimensions, tier discounts, and special periodic rates."`

	Policy         *Policy         `rel:"belongs_to,notnull" comment:"Parent healthcare policy"`
	Rate           *coremodel.Rate `rel:"belongs_to,notnull" comment:"Effective-dated core rate primitive"`
	CustomerTier   string          `attr:"customer_tier,size:32,notnull" comment:"Customer tier: STANDARD, SILVER, GOLD, VIP, CORPORATE, SENIOR"`
	CoverageScope  string          `attr:"coverage_scope,size:32,nullable" comment:"INDIVIDUAL, FAMILY_FLOATER, GROUP"`
	AgeBandMin     *int            `attr:"age_band_min,nullable" comment:"Optional minimum age inclusive"`
	AgeBandMax     *int            `attr:"age_band_max,nullable" comment:"Optional maximum age inclusive"`
	DiscountPct    float64         `attr:"discount_pct,precision:5;2" comment:"Tier or promotional discount percentage"`
	DiscountAmount float64         `attr:"discount_amount,precision:12;2" comment:"Fixed discount amount"`
	RateScope      string          `attr:"rate_scope,size:24,notnull" comment:"Rating context: BASE, TIER_DISCOUNT, SPECIAL_PERIOD"`
}
