package hcprovidermodel

import (
	"time"
	"valluvapp/dmodels/coremodel"
	"valluvapp/shared"
)

const SCHEMA_NAME = "hcprovider"

const MODULE_NAME = SCHEMA_NAME + shared.MODEL_SUFFIX

type Patient struct {
	coremodel.UpdatableEntityWithEffective
	coremodel.WithAddresses
	coremodel.Person
	_ shared.EntityComment `comment:"Maintains demographic and master identification records for an individual healthcare patient."`

	shared.HasUnique       `unique:"MRN"`
	shared.HasDisplaySpec  `fields:"MRN,FirstName,LastName" format:"%s %s %s"`
	shared.HasSearchParams `fields:"MRN,LastName,FirstName,DateOfBirth,IdValue"`
	shared.HasOLAPSpec     `kind:"dimension" mdm_domain:"party" mdm_keys:"IdType,IdValue;Email;MRN" age_base:"DateOfBirth"`
	MRN                   string  `attr:"mrn,size:32" comment:"Unique medical record number assigned by the healthcare facility."`
	IdType                string  `attr:"id_type,size:32" olap:"dim" comment:"Type of official identification document (e.g., PASSPORT, NATIONAL_ID, DRIVERS_LICENSE)."`
	IdValue               string  `attr:"id_value,size:64" comment:"The alphanumeric value of the official identification document."`
	Gender                string  `attr:"gender,size:20" olap:"dim" comment:"Reported biological sex or gender identity of the patient."`
	Phone                 *string `attr:"phone,nullable,size:30" comment:"Primary contact phone number for the patient."`
	Email                 *string `attr:"email,nullable,size:255" comment:"Primary email address for the patient."`

	EpisodesOfCare     []*EpisodeOfCare     `rel:"has_many,nullable"`
	Visits             []*Visit             `rel:"has_many,nullable"`
	Admissions         []*Admission         `rel:"has_many,nullable"`
	CoursesOfTreatment []*CourseOfTreatment `rel:"has_many,nullable"`
	Orders             []*Order             `rel:"has_many,nullable"`
	Charges            []*EncounterCharge   `rel:"has_many,nullable"`
}

type Staff struct {
	coremodel.UpdatableEntityWithEffective
	coremodel.WithAddresses
	coremodel.Person
	_ shared.HasOverrides  `type:"Person" fields:"FirstName:notnull,LastName:notnull"`
	_ shared.EntityComment `comment:"Represents hospital personnel including doctors, nurses, and administrative attendants involved in patient care."`

	shared.HasUnique       `unique:"StaffNumber"`
	shared.HasDisplaySpec  `fields:"StaffNumber,FirstName,LastName" format:"%s %s %s"`
	shared.HasSearchParams `fields:"StaffNumber,LastName,FirstName,Role,Specialization"`
	shared.HasOLAPSpec     `kind:"dimension" mdm_domain:"sub_party" mdm_keys:"StaffNumber"`
	StaffNumber           string  `attr:"staff_number,size:32" comment:"Unique employee identifier or staff badge number."`
	Role                  string  `attr:"role,size:30" olap:"dim" comment:"Primary operational role within the hospital (e.g., DOCTOR, NURSE, ATTENDANT, RECEPTIONIST)."`
	Specialization        *string `attr:"specialization,nullable,size:100" olap:"dim" comment:"Medical or professional specialty if applicable (e.g., Cardiology, General Practice)."`
	LicenseNumber         *string `attr:"license_number,nullable,size:50" comment:"Professional practice license or registration number."`

	AttendedVisits []*Visit `rel:"has_many,nullable"`
	AuthOrders     []*Order `rel:"has_many,nullable"`
}

type EpisodeOfCare struct {
	coremodel.UpdatableEntityWithEffective
	shared.HasOLAPSpec `kind:"fact" event_date:"Since" status:"Status" scope_cols:"patient_state"`
	_                  shared.EntityComment `comment:"Groups a sequence of clinical visits, treatments, and encounters related to a specific health condition or illness episode."`

	ChiefComplaint *string `attr:"chief_complaint,nullable,type:text" olap:"ignore" comment:"The primary medical concern or symptom that initiated this healthcare episode."`
	Status         string  `attr:"status,size:30" olap:"status" comment:"Current lifecycle status of the episode (e.g., ACTIVE, COMPLETED, CANCELLED)."`

	Patient            Patient              `rel:"belongs_to"`
	Visits             []*Visit             `rel:"has_many,nullable"`
	CoursesOfTreatment []*CourseOfTreatment `rel:"has_many,nullable"`
}

type Visit struct {
	coremodel.UpdatableEntityWithEffective
	shared.HasSearchParams `fields:"VisitNumber,FacilityCode,Setting,Status,Patient.MRN"`
	shared.HasOLAPSpec     `kind:"fact" event_date:"Since" status:"Status" scope_cols:"patient_state,facility_code"`
	_                  shared.EntityComment `comment:"Represents an individual clinical encounter or OPD appointment between a patient and hospital staff."`

	VisitNumber  *string `attr:"visit_number,size:32,nullable" comment:"Optional unique visit or encounter number"`
	FacilityCode string  `attr:"facility_code,size:32,nullable" olap:"dim" comment:"Hospital campus, clinic, or facility location code where the encounter took place"`
	Setting      string  `attr:"setting,size:24,nullable" olap:"dim" comment:"Clinical setting: OPD, ER, DAYCARE, TELEHEALTH"`
	Status      string  `attr:"status,size:24,nullable" olap:"status" comment:"Visit lifecycle status: SCHEDULED, CHECKED_IN, IN_PROGRESS, COMPLETED, CANCELLED"`
	VisitType            string  `attr:"visit_type,size:50" olap:"dim" comment:"Classification or setting of the encounter (e.g., Initial Consultation, Follow-up, Emergency OPD)."`
	PrimaryDiagnosisCode *string `attr:"primary_diagnosis_code,size:16,nullable" olap:"dim" comment:"Primary ICD-10 diagnosis code recorded for this clinical encounter."`
	Vitals               *string `attr:"vitals,nullable,type:text" olap:"ignore" comment:"Recorded vital signs such as blood pressure, heart rate, temperature, and weight."`
	Notes       *string `attr:"notes,nullable,type:text" olap:"ignore" comment:"Clinical notes and observations recorded during the consultation."`

	Episode            *EpisodeOfCare       `rel:"belongs_to,nullable"`
	Patient            Patient              `rel:"belongs_to"`
	PrimaryDoctor      *Staff               `rel:"belongs_to,nullable" comment:"Primary consulting clinician for this encounter"`
	ServiceItem        *ServiceItem         `rel:"belongs_to,nullable" comment:"Billable clinical service product (e.g., Cardiology OPD Consultation)"`
	CoursesOfTreatment []*CourseOfTreatment `rel:"has_many,nullable"`
	Orders             []*Order             `rel:"has_many,nullable"`
	Charges            []*EncounterCharge   `rel:"has_many,nullable"`
	AttendedBy         []*Staff             `rel:"many_to_many,nullable"`
}

type CourseOfTreatment struct {
	coremodel.UpdatableEntityWithEffective
	shared.HasDisplaySpec `fields:"TreatmentName" format:"%s"`
	shared.HasOLAPSpec    `kind:"fact" event_date:"Since" status:"Status"`
	_                     shared.EntityComment `comment:"Tracks a structured plan of medical therapies, procedures, or care management prescribed during an episode or visit."`

	TreatmentName string  `attr:"treatment_name,size:150" olap:"dim" comment:"Name or title of the prescribed course of treatment."`
	Description   *string `attr:"description,nullable,type:text" olap:"ignore" comment:"Detailed clinical narrative describing the therapeutic plan and objectives."`
	Status        string  `attr:"status,size:50" olap:"status" comment:"Current lifecycle status of the treatment plan (e.g., Active, Completed, Cancelled)."`

	Episode          *EpisodeOfCare    `rel:"belongs_to,nullable"`
	Visit            *Visit            `rel:"belongs_to,nullable"`
	Admission        *Admission        `rel:"belongs_to,nullable" comment:"Associated inpatient admission, if applicable"`
	TreatmentPackage *TreatmentPackage `rel:"belongs_to,nullable" comment:"Standardized treatment package guiding this care plan"`
	Patient          *Patient          `rel:"belongs_to"`
}

type Order struct {
	coremodel.UpdatableEntityWithEffective
	shared.HasSearchParams `fields:"OrderType,Status,Priority,Patient.MRN,Doctor.StaffNumber"`
	shared.HasOLAPSpec     `kind:"fact" event_date:"Since" status:"Status" scope_cols:"patient_state,visit_facility_code,admission_facility_code"`
	_                  shared.EntityComment `comment:"Represents a clinical order issued during a visit or admission, encompassing medications, laboratory tests, radiology, physiotherapy, or other clinical procedures."`

	OrderType string `attr:"order_type,size:30" olap:"dim" comment:"Category of the clinical order (e.g., MEDICATION, LAB, RADIOLOGY, PHYSIOTHERAPY, PROCEDURE)."`
	Status    string `attr:"status,size:30" olap:"status" comment:"Fulfillment status of the order (e.g., ISSUED, IN_PROGRESS, COMPLETED, CANCELLED)."`
	Priority  string `attr:"priority,size:20" olap:"dim" comment:"Urgency level of the order (e.g., ROUTINE, URGENT, STAT)."`

	Visit     *Visit       `rel:"belongs_to,nullable"`
	Admission *Admission   `rel:"belongs_to,nullable" comment:"Inpatient admission during which this order was issued"`
	Patient   *Patient     `rel:"belongs_to"`
	Doctor    *Staff       `rel:"belongs_to"`
	Items     []*OrderItem `rel:"has_many,nullable"`
}

type OrderItem struct {
	coremodel.UpdatableEntityWithEffective
	shared.HasOLAPSpec `kind:"fact" event_date:"Since"`
	_                  shared.EntityComment `comment:"Details an individual line item within a clinical order, supporting medications, diagnostic tests, therapy sessions, or specific instructions."`

	ItemName     string       `attr:"item_name,size:150" olap:"dim" comment:"Name of the medication, test (e.g., ECG, CBC), imaging procedure (e.g., Chest X-Ray), or therapy."`
	Category     string       `attr:"category,size:50" olap:"dim" comment:"Sub-classification of the item (e.g., PHARMACEUTICAL, PATHOLOGY, IMAGING, THERAPY)."`
	Dosage       *string      `attr:"dosage,nullable,size:50" olap:"dim" comment:"Strength or dose amount if the item is a medication (e.g., 500mg)."`
	Frequency    *string      `attr:"frequency,nullable,size:50" olap:"dim" comment:"Administration or execution frequency (e.g., Twice daily, Once, As needed)."`
	Duration     *string      `attr:"duration,nullable,size:50" olap:"dim" comment:"Duration for medications or therapy courses (e.g., 7 days, 2 weeks)."`
	Instructions *string      `attr:"instructions,nullable,type:text" olap:"ignore" comment:"Specific instructions for execution, patient preparation, or administration (e.g., Fasting required, Take after meals)."`
	Quantity     float64      `attr:"quantity,precision:10;2" olap:"measure" comment:"Ordered units"`
	DeliveredQty float64      `attr:"delivered_qty,precision:10;2" olap:"measure" comment:"Delivered or administered units"`
	ServiceItem  *ServiceItem `rel:"belongs_to,nullable" comment:"Catalog clinical service item for pricing and package matching"`

	Order Order `rel:"belongs_to"`
}

type ServiceItem struct {
	coremodel.DeletableEntityWithEffective
	coremodel.WithAttachments
	shared.HasUnique       `unique:"ServiceCode;ProductId"`
	shared.HasDisplaySpec  `fields:"ServiceCode,ServiceName,ServiceCategory" format:"[%s] %s (%s)"`
	shared.HasSearchParams `fields:"ServiceCode,ServiceName,ServiceCategory,Department"`
	shared.HasOLAPSpec     `kind:"dimension" mdm_domain:"product" mdm_keys:"ServiceCode"`
	_                     shared.HasReadOnlyVirtual `fields:"Product.ProductCode, Product.LifecycleStatus"`
	_                     shared.EntityComment      `comment:"Atomic billable clinical offering (OPD consult, IPD visit, bed-day, surgery, OT, anesthesia, lab, pharmacy) linked 1-to-1 with core.product."`

	Product         *coremodel.Product `rel:"belongs_to,nullable" comment:"1-to-1 link to core.product governing catalog lifecycle"`
	ServiceCode     string             `attr:"service_code,size:64,notnull" comment:"Unique hospital service code"`
	ServiceName     string             `attr:"service_name,size:150,notnull" olap:"dim" comment:"Display name of the clinical service"`
	ServiceCategory string             `attr:"service_category,size:32,notnull" olap:"dim" comment:"OPD_CONSULT, IPD_VISIT, BED_DAY, SURGERY, OT_CHARGE, ANESTHESIA, DIAGNOSTIC, PHARMACY, CONSUMABLE"`
	Department      string             `attr:"department,size:64,nullable" olap:"dim" comment:"Clinical department (e.g., Cardiology, General Surgery)"`
	StandardCode    *string            `attr:"standard_code,size:32,nullable" olap:"dim" comment:"Standard terminology code (CPT, LOINC, SNOMED)"`
	IsSurgical      bool               `attr:"is_surgical" olap:"dim" comment:"True if this service represents a surgical or OT procedure"`
	RateSheets      []*CareRateSheet   `rel:"has_many,nullable" comment:"Effective-dated rates by payer category, tier, and ward class"`
}

type TreatmentPackage struct {
	coremodel.DeletableEntityWithEffective
	coremodel.WithAttachments
	shared.HasUnique       `unique:"PackageCode;ProductId"`
	shared.HasDisplaySpec  `fields:"PackageCode,PackageName,CareSetting" format:"[%s] %s (%s)"`
	shared.HasSearchParams `fields:"PackageCode,PackageName,CareSetting"`
	shared.HasOLAPSpec     `kind:"dimension" mdm_domain:"product" mdm_keys:"PackageCode"`
	_                     shared.HasReadOnlyVirtual `fields:"Product.ProductCode, Product.LifecycleStatus"`
	_                     shared.EntityComment      `comment:"Composite clinical care package (e.g., inpatient treatment with or without surgery) linked 1-to-1 with core.product."`

	Product          *coremodel.Product  `rel:"belongs_to,nullable" comment:"1-to-1 link to core.product governing catalog lifecycle"`
	PackageCode      string              `attr:"package_code,size:64,notnull" comment:"Unique clinical package code"`
	PackageName      string              `attr:"package_name,size:150,notnull" olap:"dim" comment:"Descriptive name of the care package"`
	CareSetting      string              `attr:"care_setting,size:24,notnull" olap:"dim" comment:"IPD, DAYCARE, or OPD"`
	SupportsSurgery  bool                `attr:"supports_surgery" olap:"dim" comment:"True if the package supports both surgical and non-surgical care paths"`
	DefaultWardClass string              `attr:"default_ward_class,size:32,nullable" olap:"dim" comment:"Default ward class covered: GENERAL, SEMI_PRIVATE, PRIVATE, ICU"`
	IncludedStayDays uint16              `attr:"included_stay_days" comment:"Base hospital stay days included in the package"`
	Components       []*PackageComponent `rel:"has_many,nullable" comment:"Bill of clinical service items composing this package"`
	RateSheets       []*CareRateSheet    `rel:"has_many,nullable" comment:"Package pricing across surgical/non-surgical paths, tiers, and special periods"`
}

type PackageComponent struct {
	coremodel.DeletableEntityWithEffective
	shared.HasOLAPSpec `kind:"dimension"`
	_                  shared.HasReadOnlyVirtual `fields:"TreatmentPackage.PackageCode, ServiceItem.ServiceCode, ServiceItem.ServiceName"`
	_                  shared.EntityComment      `comment:"Defines a clinical service component inside a TreatmentPackage and whether it applies with or without surgery."`

	TreatmentPackage *TreatmentPackage `rel:"belongs_to,notnull" comment:"Parent care package"`
	ServiceItem      *ServiceItem      `rel:"belongs_to,notnull" comment:"Included or optional clinical service item"`
	InclusionMode    string            `attr:"inclusion_mode,size:32,notnull" olap:"dim" comment:"ALWAYS_INCLUDED, ONLY_WITH_SURGERY, ONLY_WITHOUT_SURGERY, OPTIONAL_ADDON"`
	ChargeRule       string            `attr:"charge_rule,size:32,notnull" olap:"dim" comment:"BUNDLED_INCLUDED, INCLUDED_UP_TO_CAP, EXTRA_BILLABLE"`
	IncludedQty      float64           `attr:"included_qty,precision:10;2" olap:"measure" comment:"Quantity covered under the package"`
	SequenceNo       int               `attr:"sequence_no,nullable" comment:"Display or clinical sequence order"`
}

type CareRateSheet struct {
	coremodel.DeletableEntityWithEffective
	shared.HasDisplaySpec `fields:"CustomerTier,PayerCategory,RateScope" format:"%s / %s (%s)"`
	shared.HasOLAPSpec    `kind:"dimension" mdm_domain:"rate"`
	_                     shared.HasReadOnlyVirtual `fields:"ServiceItem.ServiceCode, TreatmentPackage.PackageCode, Rate.RateCode, Rate.UnitAmount"`
	_                     shared.EntityComment      `comment:"Composes effective-dated core.rate records with hospital rating dimensions (tier, payer, ward class, surgery flag, and special periodic rates)."`

	ServiceItem      *ServiceItem      `rel:"belongs_to,nullable" comment:"Atomic service item being priced (mutually exclusive with TreatmentPackage)"`
	TreatmentPackage *TreatmentPackage `rel:"belongs_to,nullable" comment:"Composite treatment package being priced"`
	Rate             *coremodel.Rate   `rel:"belongs_to,notnull" comment:"Effective-dated core rate primitive"`
	CustomerTier     string            `attr:"customer_tier,size:32,notnull" olap:"dim" comment:"Patient/customer tier: STANDARD, SILVER, GOLD, VIP, CORPORATE, SENIOR"`
	PayerCategory    string            `attr:"payer_category,size:32,notnull" olap:"dim" comment:"Billing channel: SELF_PAY, INSURER, CORPORATE, GOVERNMENT"`
	WardClass        string            `attr:"ward_class,size:32,nullable" olap:"dim" comment:"Applicable room/ward class: GENERAL, SEMI_PRIVATE, PRIVATE, ICU"`
	WithSurgery      *bool             `attr:"with_surgery,nullable" olap:"dim" comment:"Null applies to all; true applies to surgical path; false applies to medical non-surgical path"`
	DiscountPct      float64           `attr:"discount_pct,precision:5;2" comment:"Tier or promotional discount percentage"`
	DiscountAmount   float64           `attr:"discount_amount,precision:12;2" comment:"Fixed discount amount"`
	RateScope        string            `attr:"rate_scope,size:24,notnull" olap:"dim" comment:"BASE, TIER_DISCOUNT, SPECIAL_PERIOD"`
}

type Admission struct {
	coremodel.UpdatableEntityWithEffective
	coremodel.WithAttachments
	shared.HasUnique       `unique:"AdmissionNumber"`
	shared.HasDisplaySpec  `fields:"AdmissionNumber,Status,WardClass" format:"%s (%s - %s)"`
	shared.HasSearchParams `fields:"AdmissionNumber,FacilityCode,Status,WardClass,Patient.MRN"`
	shared.HasOLAPSpec     `kind:"fact" event_date:"AdmittedAt" status:"Status" scope_cols:"patient_state,facility_code"`
	_                     shared.HasReadOnlyVirtual `fields:"Patient.MRN, TreatmentPackage.PackageCode"`
	_                     shared.EntityComment      `comment:"Tracks an inpatient hospital stay, selected treatment package, surgical flag, bed assignment, and associated charges."`

	AdmissionNumber  string               `attr:"admission_number,size:32,notnull" comment:"Unique inpatient admission identifier"`
	FacilityCode     string               `attr:"facility_code,size:32,nullable" olap:"dim" comment:"Hospital campus or facility location code where the inpatient admission took place"`
	AdmissionType    string               `attr:"admission_type,size:24,notnull" olap:"dim" comment:"ELECTIVE, EMERGENCY, DAYCARE"`
	Status           string               `attr:"status,size:32,notnull" olap:"status" comment:"PRE_ADMITTED, ADMITTED, IN_OT, RECOVERY, DISCHARGE_PENDING, DISCHARGED, CANCELLED"`
	WithSurgery      bool                 `attr:"with_surgery" olap:"dim" comment:"True if inpatient stay involves surgical intervention"`
	WardClass        string               `attr:"ward_class,size:32,nullable" olap:"dim" comment:"Assigned ward class: GENERAL, SEMI_PRIVATE, PRIVATE, ICU"`
	BedNumber        *string              `attr:"bed_number,size:32,nullable" olap:"dim" comment:"Assigned room or bed code"`
	AdmittedAt       time.Time            `attr:"admitted_at,timestamp,notnull" olap:"event_date" comment:"Admission timestamp"`
	DischargedAt     *time.Time           `attr:"discharged_at,timestamp,nullable" olap:"date_dim" comment:"Discharge timestamp"`
	Patient          *Patient             `rel:"belongs_to,notnull" comment:"Admitted patient"`
	Episode          *EpisodeOfCare       `rel:"belongs_to,nullable" comment:"Parent episode of care"`
	AttendingDoctor  *Staff               `rel:"belongs_to,nullable" comment:"Primary attending clinician"`
	TreatmentPackage *TreatmentPackage    `rel:"belongs_to,nullable" comment:"Sold inpatient care package, if enrolled in a package"`
	Orders           []*Order             `rel:"has_many,nullable" comment:"Clinical orders issued during this admission"`
	Charges          []*EncounterCharge   `rel:"has_many,nullable" comment:"All itemized charges accumulated during this admission"`
	Coverages        []*EncounterCoverage `rel:"has_many,nullable" comment:"Verified insurance/TPA coverages linked to this admission"`
}

type EncounterCoverage struct {
	coremodel.UpdatableEntityWithEffective
	coremodel.WithAttachments
	shared.HasOLAPSpec `kind:"fact" event_date:"Since" status:"VerificationStatus" mdm_xref:"payer_member:MemberNumber" scope_cols:"patient_state,admission_facility_code"`
	_                  shared.EntityComment `comment:"Decoupled payer/TPA coverage and pre-authorization verification record for a patient encounter or admission."`

	Patient            *Patient       `rel:"belongs_to,notnull"`
	Episode            *EpisodeOfCare `rel:"belongs_to,nullable"`
	Admission          *Admission     `rel:"belongs_to,nullable"`
	PayerName          string         `attr:"payer_name,size:150,notnull" olap:"dim" comment:"Insurer or TPA organization name"`
	PolicyNumber       string         `attr:"policy_number,size:64,notnull" olap:"dim" comment:"Policy or plan identifier"`
	MemberNumber       string         `attr:"member_number,size:64,notnull" olap:"dim" comment:"Subscriber or dependent ID"`
	PreAuthNumber      *string        `attr:"pre_auth_number,size:64,nullable" comment:"Approved prior authorization reference"`
	ApprovedAmount     float64        `attr:"approved_amount,precision:12;2" olap:"measure" comment:"Pre-authorized insurer coverage limit"`
	VerificationStatus string         `attr:"verification_status,size:24,notnull" olap:"status" comment:"PENDING, VERIFIED, PREAUTH_APPROVED, DENIED"`
}

type EncounterCharge struct {
	coremodel.UpdatableEntity
	shared.HasSearchParams `fields:"ChargeDate,BillableStatus,Patient.MRN,Visit.VisitNumber,Admission.AdmissionNumber"`
	shared.HasOLAPSpec     `kind:"fact" event_date:"ChargeDate" status:"BillableStatus" scope_cols:"patient_state,visit_facility_code,admission_facility_code"`
	_                  shared.HasReadOnlyVirtual `fields:"ServiceItem.ServiceCode, ServiceItem.ServiceName, CareRateSheet.CustomerTier"`
	_                  shared.EntityComment      `comment:"Itemized billable charge for OPD visits, IPD room days, surgeries, OT, diagnostics, and consumables with package vs extra split."`

	Patient              *Patient       `rel:"belongs_to,notnull"`
	Visit                *Visit         `rel:"belongs_to,nullable"`
	Admission            *Admission     `rel:"belongs_to,nullable"`
	OrderItem            *OrderItem     `rel:"belongs_to,nullable"`
	ServiceItem          *ServiceItem   `rel:"belongs_to,notnull"`
	CareRateSheet        *CareRateSheet `rel:"belongs_to,nullable"`
	ChargeDate           time.Time      `attr:"charge_date,timestamp,notnull" olap:"event_date" comment:"Timestamp when the charge was incurred"`
	Quantity             float64        `attr:"quantity,precision:10;2" olap:"measure" comment:"Billable units"`
	UnitPrice            float64        `attr:"unit_price,precision:12;2" olap:"measure" comment:"Resolved rate per unit"`
	GrossAmount          float64        `attr:"gross_amount,precision:12;2" olap:"measure" comment:"Gross amount before discounts and package absorption"`
	DiscountAmount       float64        `attr:"discount_amount,precision:12;2" olap:"measure" comment:"Tier or promotional discount applied"`
	PackageCoveredAmount float64        `attr:"package_covered_amount,precision:12;2" olap:"measure" comment:"Amount absorbed by an active TreatmentPackage"`
	InsurerPayableAmount float64        `attr:"insurer_payable_amount,precision:12;2" olap:"measure" comment:"Amount claimable against insurer/TPA"`
	PatientPayableAmount float64        `attr:"patient_payable_amount,precision:12;2" olap:"measure" comment:"Net patient out-of-pocket payable"`
	BillableStatus       string         `attr:"billable_status,size:24,notnull" olap:"status" comment:"UNBILLED, INCLUDED_IN_PACKAGE, BILLED, SETTLED, WAIVED"`
}
