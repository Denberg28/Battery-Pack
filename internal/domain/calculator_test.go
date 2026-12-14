package domain

import "testing"

func TestValidateSpec(t *testing.T) {
	valid := PackSpec{
		Chemistry:         "li-ion",
		CellFormat:        "18650",
		Series:            13,
		Parallel:          4,
		CellCapacityMah:   3000,
		CellMaxDischargeA: 10,
		TargetLoadA:       25,
		PeakLoadA:         35,
	}
	if err := ValidateSpec(valid); err != nil {
		t.Fatalf("expected valid spec, got error: %v", err)
	}

	cases := []struct {
		name string
		mod  func(*PackSpec)
	}{
		{"unknown chemistry", func(s *PackSpec) { s.Chemistry = "nicd" }},
		{"zero series", func(s *PackSpec) { s.Series = 0 }},
		{"zero parallel", func(s *PackSpec) { s.Parallel = 0 }},
		{"zero capacity", func(s *PackSpec) { s.CellCapacityMah = 0 }},
		{"negative load", func(s *PackSpec) { s.TargetLoadA = -1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := valid
			tc.mod(&s)
			if err := ValidateSpec(s); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestEvaluateProjectElectricalAndHighVoltage(t *testing.T) {
	p := Project{
		Spec: PackSpec{
			Chemistry:         "li-ion",
			CellFormat:        "18650",
			Series:            14,
			Parallel:          4,
			CellCapacityMah:   3000,
			CellMaxDischargeA: 10,
			CellInternalMohm:  28,
			TargetLoadA:       30,
			PeakLoadA:         40,
		},
		CheckedSteps: map[string]bool{},
	}

	ev := EvaluateProject(p)
	if ev.TotalCells != 56 {
		t.Fatalf("expected 56 cells, got %d", ev.TotalCells)
	}
	if ev.NominalVoltageV != 50.4 {
		t.Fatalf("expected 50.4V nominal, got %.2f", ev.NominalVoltageV)
	}
	if ev.FullChargeVoltageV != 58.8 {
		t.Fatalf("expected 58.8V full, got %.2f", ev.FullChargeVoltageV)
	}
	if !ev.HighVoltageHazard {
		t.Fatalf("expected HighVoltageHazard=true for 14S Li-ion")
	}
	if ev.Conductors.BalanceLeadCount != 15 {
		t.Fatalf("expected 15 balance leads (B- + 14S), got %d", ev.Conductors.BalanceLeadCount)
	}
	if ev.OverallStatus == "BLOCKED" {
		t.Fatalf("did not expect BLOCKED status for valid 14S4P at 30A / 40A CDR")
	}

	// Exceeding pack CDR must trigger BLOCKED
	p.Spec.TargetLoadA = 50
	evOver := EvaluateProject(p)
	if evOver.OverallStatus != "BLOCKED" {
		t.Fatalf("expected BLOCKED when targetLoadA > packCDR, got %s", evOver.OverallStatus)
	}
}

func TestEvaluateCellsDeltaAndQuarantine(t *testing.T) {
	p := Project{
		Spec: PackSpec{
			Chemistry:         "li-ion",
			CellFormat:        "18650",
			Series:            2,
			Parallel:          2,
			CellCapacityMah:   3000,
			CellMaxDischargeA: 10,
			TargetLoadA:       10,
		},
		Cells: []CellEntry{
			{ID: "C1", VoltageV: 3.70, CapacityMah: 3000},
			{ID: "C2", VoltageV: 3.90, CapacityMah: 3000}, // 0.20V delta -> BLOCKED
			{ID: "C3", VoltageV: 3.71, CapacityMah: 2990},
			{ID: "C4", VoltageV: 2.10, CapacityMah: 3010}, // Over-discharged -> UNSAFE
		},
		CheckedSteps: map[string]bool{},
	}

	ev := EvaluateProject(p)
	if ev.CellGrading.DeltaStatus != "BLOCKED" {
		t.Fatalf("expected DeltaStatus=BLOCKED, got %s", ev.CellGrading.DeltaStatus)
	}
	if len(ev.CellGrading.FlaggedCellIDs) != 1 || ev.CellGrading.FlaggedCellIDs[0] != "C4" {
		t.Fatalf("expected C4 flagged as unsafe, got %v", ev.CellGrading.FlaggedCellIDs)
	}
	if ev.PhaseStatuses[1].GateStatus != "BLOCKED" {
		t.Fatalf("expected Phase 2 gate BLOCKED, got %s", ev.PhaseStatuses[1].GateStatus)
	}

	// Balance C2 and quarantine C4, add healthy replacement C5
	p.Cells[1].VoltageV = 3.72
	p.Cells[3].Quarantined = true
	p.Cells = append(p.Cells, CellEntry{ID: "C5", VoltageV: 3.71, CapacityMah: 3010})

	evFixed := EvaluateProject(p)
	if evFixed.CellGrading.DeltaStatus != "SAFE" {
		t.Fatalf("expected DeltaStatus=SAFE after balancing, got %s (delta=%.3f)", evFixed.CellGrading.DeltaStatus, evFixed.CellGrading.VoltageDeltaV)
	}
	if len(evFixed.CellGrading.FlaggedCellIDs) != 0 {
		t.Fatalf("expected 0 flagged cells after quarantining C4, got %v", evFixed.CellGrading.FlaggedCellIDs)
	}
	if evFixed.CellGrading.GroupStatus != "SAFE" {
		t.Fatalf("expected balanced groups SAFE, got %s (spread=%.2f%%)", evFixed.CellGrading.GroupStatus, evFixed.CellGrading.GroupSpreadPct)
	}
}

func TestEvaluateHarnessPrePlugGate(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	base := Project{
		Spec: PackSpec{
			Chemistry:         "li-ion",
			CellFormat:        "18650",
			Series:            4,
			Parallel:          2,
			CellCapacityMah:   3000,
			CellMaxDischargeA: 10,
			TargetLoadA:       10,
			ReferenceCellV:    3.70,
		},
		CheckedSteps: map[string]bool{
			"p8-probe-pins":        true,
			"p8-confirm-gate-pass": true,
			"p8-verify-p-output":   true,
		},
	}

	// Valid ascending readings -> PASS
	pPass := base
	pPass.HarnessReadings = []HarnessReading{
		{PinIndex: 1, MeasuredV: f(3.70)},
		{PinIndex: 2, MeasuredV: f(7.41)},
		{PinIndex: 3, MeasuredV: f(11.10)},
		{PinIndex: 4, MeasuredV: f(14.80)},
	}
	evPass := EvaluateProject(pPass)
	if !evPass.HarnessCheck.AllVerified || evPass.HarnessCheck.Status != "PASS" {
		t.Fatalf("expected harness PASS, got %+v", evPass.HarnessCheck)
	}
	if evPass.PhaseStatuses[7].GateStatus != "PASS" {
		t.Fatalf("expected Phase 8 gate PASS, got %s", evPass.PhaseStatuses[7].GateStatus)
	}

	// Reversed polarity on pin 1 -> BLOCKED
	pRev := base
	pRev.HarnessReadings = []HarnessReading{
		{PinIndex: 1, MeasuredV: f(-3.70)},
	}
	evRev := EvaluateProject(pRev)
	if !evRev.HarnessCheck.HasErrors || evRev.HarnessCheck.Status != "BLOCKED" {
		t.Fatalf("expected BLOCKED on reversed polarity, got %+v", evRev.HarnessCheck)
	}

	// Swapped B2 and B3 leads -> negative step on B3 -> BLOCKED
	pSwap := base
	pSwap.HarnessReadings = []HarnessReading{
		{PinIndex: 1, MeasuredV: f(3.70)},
		{PinIndex: 2, MeasuredV: f(11.10)}, // skipped group (+7.40V)
		{PinIndex: 3, MeasuredV: f(7.40)},  // backwards step (-3.70V)
		{PinIndex: 4, MeasuredV: f(14.80)},
	}
	evSwap := EvaluateProject(pSwap)
	if !evSwap.HarnessCheck.HasErrors || evSwap.PhaseStatuses[7].GateStatus != "BLOCKED" {
		t.Fatalf("expected BLOCKED on swapped balance leads, got status=%s phase8=%s", evSwap.HarnessCheck.Status, evSwap.PhaseStatuses[7].GateStatus)
	}
}
