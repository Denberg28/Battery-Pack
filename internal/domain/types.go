package domain

import "time"

/* Domain — Core pack specification
   Authoritative user-configured inputs for a battery pack build. Units are
   explicit in field names (V, A, Mah, Mohm) to avoid unit ambiguity. */

type PackSpec struct {
	Chemistry         string  `json:"chemistry"`
	CellFormat        string  `json:"cellFormat"`
	Series            int     `json:"series"`
	Parallel          int     `json:"parallel"`
	CellCapacityMah   float64 `json:"cellCapacityMah"`
	CellMaxDischargeA float64 `json:"cellMaxDischargeA"`
	CellInternalMohm  float64 `json:"cellInternalMohm"`
	TargetLoadA       float64 `json:"targetLoadA"`
	PeakLoadA         float64 `json:"peakLoadA"`
	ReferenceCellV    float64 `json:"referenceCellV"`
}

/* Domain — Cell grading and harness measurements
   CellEntry holds individual bench measurements prior to paralleling.
   HarnessReading holds multimeter voltages taken on the unplugged BMS connector. */

type CellEntry struct {
	ID            string  `json:"id"`
	VoltageV      float64 `json:"voltageV"`
	CapacityMah   float64 `json:"capacityMah"`
	InternalMohm  float64 `json:"internalMohm"`
	DamagedWrap   bool    `json:"damagedWrap"`
	Quarantined   bool    `json:"quarantined"`
	Notes         string  `json:"notes,omitempty"`
}

type HarnessReading struct {
	PinIndex  int      `json:"pinIndex"`
	MeasuredV *float64 `json:"measuredV"`
}

/* Domain — Persisted project record
   Owned by internal/storage/store.go. SchemaVersion enables safe future migration. */

type Project struct {
	SchemaVersion   int              `json:"schemaVersion"`
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Notes           string           `json:"notes"`
	Spec            PackSpec         `json:"spec"`
	Cells           []CellEntry      `json:"cells"`
	CheckedSteps    map[string]bool  `json:"checkedSteps"`
	HarnessReadings []HarnessReading `json:"harnessReadings"`
	CreatedAt       time.Time        `json:"createdAt"`
	UpdatedAt       time.Time        `json:"updatedAt"`
}

type ProjectSummary struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Chemistry       string    `json:"chemistry"`
	ConfigLabel     string    `json:"configLabel"`
	NominalVoltageV float64   `json:"nominalVoltageV"`
	EnergyWh        float64   `json:"energyWh"`
	CompletedSteps  int       `json:"completedSteps"`
	TotalSteps      int       `json:"totalSteps"`
	SafetyStatus    string    `json:"safetyStatus"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

/* Domain — Safety catalog and reference metadata
   Served read-only by /api/catalog so UI and backend share one definition. */

type ChemistrySpec struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	NominalV        float64 `json:"nominalV"`
	FullChargeV     float64 `json:"fullChargeV"`
	CutoffV         float64 `json:"cutoffV"`
	HardMinRejectV  float64 `json:"hardMinRejectV"`
	HardMaxRejectV  float64 `json:"hardMaxRejectV"`
	StorageV        float64 `json:"storageV"`
	Guidance        string  `json:"guidance"`
}

type CellFormatSpec struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	DefaultMah       float64 `json:"defaultMah"`
	DefaultDischarge float64 `json:"defaultDischargeA"`
	Notes            string  `json:"notes"`
}

type SafetyLimits struct {
	MaxParallelDeltaWarnV  float64 `json:"maxParallelDeltaWarnV"`
	MaxParallelDeltaBlockV float64 `json:"maxParallelDeltaBlockV"`
	MaxGroupSpreadWarnPct  float64 `json:"maxGroupSpreadWarnPct"`
	MaxGroupSpreadBlockPct float64 `json:"maxGroupSpreadBlockPct"`
	HighVoltageThresholdV  float64 `json:"highVoltageThresholdV"`
	LoadMarginWarnPct      float64 `json:"loadMarginWarnPct"`
	HarnessCellToleranceV  float64 `json:"harnessCellToleranceV"`
}

type PhaseStep struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Action         string `json:"action"`
	ErrorPrevented string `json:"errorPrevented"`
	Critical       bool   `json:"critical"`
}

type PhaseDefinition struct {
	ID           string      `json:"id"`
	Number       int         `json:"number"`
	Title        string      `json:"title"`
	Summary      string      `json:"summary"`
	ErrorTags    []string    `json:"errorTags"`
	GateType     string      `json:"gateType"`
	GateLabel    string      `json:"gateLabel"`
	RecoveryNote string      `json:"recoveryNote"`
	Steps        []PhaseStep `json:"steps"`
}

type ErrorReference struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Severity   string   `json:"severity"`
	Tags       []string `json:"tags"`
	Symptom    string   `json:"symptom"`
	RootCause  string   `json:"rootCause"`
	Prevention string   `json:"prevention"`
	Recovery   string   `json:"recovery"`
}

type Catalog struct {
	Chemistries  []ChemistrySpec  `json:"chemistries"`
	CellFormats  []CellFormatSpec `json:"cellFormats"`
	SafetyLimits SafetyLimits     `json:"safetyLimits"`
	Phases       []PhaseDefinition `json:"phases"`
	CommonErrors []ErrorReference `json:"commonErrors"`
}

/* Domain — Deterministic evaluation output
   Returned by /api/evaluate and project endpoints; drives all UI gauges,
   warnings, group plans, and phase safety gates. */

type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "PASS", "CAUTION", "BLOCKED"
	Category string `json:"category"` // "SHORT", "POLARITY", "MISMATCH", "WIRING", "ISOLATION", "THERMAL", "SAFETY", "BMS"
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Action   string `json:"action"`
}

type ConductorRecommendation struct {
	NickelSpec      string  `json:"nickelSpec"`
	NickelNote      string  `json:"nickelNote"`
	WireAWG         string  `json:"wireAwg"`
	WireNote        string  `json:"wireNote"`
	MainFuseA       float64 `json:"mainFuseA"`
	FuseNote        string  `json:"fuseNote"`
	BMSSpec         string  `json:"bmsSpec"`
	BalanceLeadCount int    `json:"balanceLeadCount"`
}

type SeriesGroupPlan struct {
	GroupIndex       int      `json:"groupIndex"`
	CellIDs          []string `json:"cellIds"`
	TotalCapacityMah float64  `json:"totalCapacityMah"`
	AvgVoltageV      float64  `json:"avgVoltageV"`
	VoltageDeltaV    float64  `json:"voltageDeltaV"`
	Status           string   `json:"status"`
}

type CellGradingReport struct {
	TotalEntered     int               `json:"totalEntered"`
	RequiredCells    int               `json:"requiredCells"`
	UsableCount      int               `json:"usableCount"`
	QuarantinedCount int               `json:"quarantinedCount"`
	MinVoltageV      float64           `json:"minVoltageV"`
	MaxVoltageV      float64           `json:"maxVoltageV"`
	VoltageDeltaV    float64           `json:"voltageDeltaV"`
	AvgVoltageV      float64           `json:"avgVoltageV"`
	DeltaStatus      string            `json:"deltaStatus"` // "PENDING", "SAFE", "CAUTION", "BLOCKED"
	GroupSpreadPct   float64           `json:"groupSpreadPct"`
	GroupStatus      string            `json:"groupStatus"` // "PENDING", "SAFE", "CAUTION", "BLOCKED"
	Groups           []SeriesGroupPlan `json:"groups"`
	FlaggedCellIDs   []string          `json:"flaggedCellIds"`
}

type HarnessPinCheck struct {
	PinIndex           int      `json:"pinIndex"`
	Label              string   `json:"label"`
	ExpectedCumulative float64  `json:"expectedCumulativeV"`
	ExpectedStepV      float64  `json:"expectedStepV"`
	MeasuredV          *float64 `json:"measuredV"`
	MeasuredStepV      *float64 `json:"measuredStepV"`
	Status             string   `json:"status"` // "PENDING", "PASS", "CAUTION", "BLOCKED"
	Message            string   `json:"message"`
}

type HarnessCheckReport struct {
	ReferenceCellV float64           `json:"referenceCellV"`
	Pins           []HarnessPinCheck `json:"pins"`
	VerifiedCount  int               `json:"verifiedCount"`
	TotalPins      int               `json:"totalPins"`
	HasErrors      bool              `json:"hasErrors"`
	AllVerified    bool              `json:"allVerified"`
	Status         string            `json:"status"` // "PENDING", "PASS", "BLOCKED"
	Summary        string            `json:"summary"`
}

type PhaseStatus struct {
	PhaseID        string `json:"phaseId"`
	Number         int    `json:"number"`
	CompletedSteps int    `json:"completedSteps"`
	TotalSteps     int    `json:"totalSteps"`
	GateStatus     string `json:"gateStatus"` // "PENDING", "PASS", "CAUTION", "BLOCKED"
	GateMessage    string `json:"gateMessage"`
}

type PackEvaluation struct {
	TotalCells         int                     `json:"totalCells"`
	NominalVoltageV    float64                 `json:"nominalVoltageV"`
	FullChargeVoltageV float64                 `json:"fullChargeVoltageV"`
	CutoffVoltageV     float64                 `json:"cutoffVoltageV"`
	PackCapacityAh     float64                 `json:"packCapacityAh"`
	PackEnergyWh       float64                 `json:"packEnergyWh"`
	PackMaxDischargeA  float64                 `json:"packMaxDischargeA"`
	LoadUtilizationPct float64                 `json:"loadUtilizationPct"`
	PackInternalMohm   float64                 `json:"packInternalMohm"`
	HighVoltageHazard  bool                    `json:"highVoltageHazard"`
	OverallStatus      string                  `json:"overallStatus"` // "READY", "CAUTION", "BLOCKED"
	Conductors         ConductorRecommendation `json:"conductors"`
	Findings           []Finding               `json:"findings"`
	CellGrading        CellGradingReport       `json:"cellGrading"`
	HarnessCheck       HarnessCheckReport      `json:"harnessCheck"`
	PhaseStatuses      []PhaseStatus           `json:"phaseStatuses"`
	CompletedSteps     int                     `json:"completedSteps"`
	TotalSteps         int                     `json:"totalSteps"`
}
