package domain

import (
	"fmt"
	"math"
	"sort"
)

/* Calculator — Spec validation
   Rejects impossible physical configurations before saving or evaluating. */

func ValidateSpec(spec PackSpec) error {
	if _, ok := FindChemistry(spec.Chemistry); !ok {
		return fmt.Errorf("unsupported chemistry %q", spec.Chemistry)
	}
	if spec.Series < 1 || spec.Series > 32 {
		return fmt.Errorf("series count must be between 1 and 32 (got %d)", spec.Series)
	}
	if spec.Parallel < 1 || spec.Parallel > 30 {
		return fmt.Errorf("parallel count must be between 1 and 30 (got %d)", spec.Parallel)
	}
	if spec.CellCapacityMah <= 0 || spec.CellCapacityMah > 500000 {
		return fmt.Errorf("cell capacity must be between 1 and 500000 mAh")
	}
	if spec.CellMaxDischargeA <= 0 || spec.CellMaxDischargeA > 1000 {
		return fmt.Errorf("cell continuous discharge rating must be > 0 A")
	}
	if spec.TargetLoadA < 0 || spec.PeakLoadA < 0 {
		return fmt.Errorf("load currents cannot be negative")
	}
	if spec.CellInternalMohm < 0 {
		return fmt.Errorf("internal resistance cannot be negative")
	}
	return nil
}

/* Calculator — Main evaluation entry point
   Pure deterministic computation producing electrical specs, conductor
   recommendations, cell grading, BMS harness checks, and phase gate statuses. */

func EvaluateProject(p Project) PackEvaluation {
	chem, ok := FindChemistry(p.Spec.Chemistry)
	if !ok {
		chem = Chemistries()[0]
	}
	series := maxInt(p.Spec.Series, 1)
	parallel := maxInt(p.Spec.Parallel, 1)
	cellMah := p.Spec.CellCapacityMah
	if cellMah <= 0 {
		cellMah = 3000
	}
	cellCDR := p.Spec.CellMaxDischargeA
	if cellCDR <= 0 {
		cellCDR = 10
	}
	targetLoad := p.Spec.TargetLoadA
	peakLoad := p.Spec.PeakLoadA
	if peakLoad < targetLoad {
		peakLoad = targetLoad
	}

	totalCells := series * parallel
	nomV := round2(float64(series) * chem.NominalV)
	fullV := round2(float64(series) * chem.FullChargeV)
	cutoffV := round2(float64(series) * chem.CutoffV)
	capAh := round2((cellMah * float64(parallel)) / 1000.0)
	energyWh := round1(nomV * capAh)
	packCDR := round1(cellCDR * float64(parallel))

	utilPct := 0.0
	if packCDR > 0 {
		utilPct = round1((targetLoad / packCDR) * 100.0)
	}

	packIR := 0.0
	if p.Spec.CellInternalMohm > 0 {
		packIR = round1((p.Spec.CellInternalMohm * float64(series)) / float64(parallel))
	}

	highVoltage := nomV >= DefaultSafetyLimits.HighVoltageThresholdV || fullV >= 50.0

	conductors := recommendConductors(chem, series, targetLoad, peakLoad, packCDR)
	findings := buildSpecFindings(chem, series, parallel, nomV, fullV, targetLoad, peakLoad, packCDR, utilPct, highVoltage)

	grading, gradingFindings := evaluateCells(p.Cells, chem, series, parallel)
	findings = append(findings, gradingFindings...)

	refCellV := p.Spec.ReferenceCellV
	if refCellV <= 0 {
		if grading.AvgVoltageV > 0 {
			refCellV = grading.AvgVoltageV
		} else {
			refCellV = chem.NominalV
		}
	}

	harness, harnessFindings := evaluateHarness(p.HarnessReadings, chem, series, refCellV)
	findings = append(findings, harnessFindings...)

	phases := AssemblyPhases()
	phaseStatuses, completedSteps, totalSteps := evaluatePhases(phases, p.CheckedSteps, grading, harness)

	overall := "READY"
	for _, f := range findings {
		if f.Severity == "BLOCKED" {
			overall = "BLOCKED"
			break
		}
		if f.Severity == "CAUTION" {
			overall = "CAUTION"
		}
	}

	return PackEvaluation{
		TotalCells:         totalCells,
		NominalVoltageV:    nomV,
		FullChargeVoltageV: fullV,
		CutoffVoltageV:     cutoffV,
		PackCapacityAh:     capAh,
		PackEnergyWh:       energyWh,
		PackMaxDischargeA:  packCDR,
		LoadUtilizationPct: utilPct,
		PackInternalMohm:   packIR,
		HighVoltageHazard:  highVoltage,
		OverallStatus:      overall,
		Conductors:         conductors,
		Findings:           findings,
		CellGrading:        grading,
		HarnessCheck:       harness,
		PhaseStatuses:      phaseStatuses,
		CompletedSteps:     completedSteps,
		TotalSteps:         totalSteps,
	}
}

/* Calculator — Conductor, fuse, and BMS sizing
   Selects conservative pure nickel strip, copper wire AWG, and inline fuse ratings. */

func recommendConductors(chem ChemistrySpec, series int, targetLoadA, peakLoadA, packCDRA float64) ConductorRecommendation {
	designA := targetLoadA
	if designA <= 0 {
		designA = packCDRA * 0.5
	}

	nickelSpec := NickelSizingTable[len(NickelSizingTable)-1].Spec
	nickelNote := NickelSizingTable[len(NickelSizingTable)-1].Note
	for _, rule := range NickelSizingTable {
		if designA <= rule.MaxCurrentA {
			nickelSpec = rule.Spec
			nickelNote = rule.Note
			break
		}
	}

	wireAWG := WireAWGTable[len(WireAWGTable)-1].AWG
	wireNote := WireAWGTable[len(WireAWGTable)-1].Note
	for _, rule := range WireAWGTable {
		if designA <= rule.MaxCurrentA {
			wireAWG = rule.AWG
			wireNote = rule.Note
			break
		}
	}

	fuseTarget := math.Ceil((designA*1.25)/5.0) * 5.0
	if fuseTarget < 5 {
		fuseTarget = 5
	}
	if peakLoadA > fuseTarget && peakLoadA <= packCDRA*1.25 {
		fuseTarget = math.Ceil(peakLoadA/5.0) * 5.0
	}

	bmsMinA := math.Ceil((math.Max(designA*1.25, 10.0))/5.0) * 5.0
	bmsSpec := fmt.Sprintf("%dS %s BMS (≥ %.0fA continuous)", series, chem.Name, bmsMinA)

	return ConductorRecommendation{
		NickelSpec:       nickelSpec,
		NickelNote:       nickelNote,
		WireAWG:          wireAWG,
		WireNote:         wireNote,
		MainFuseA:        fuseTarget,
		FuseNote:         fmt.Sprintf("Use a DC-rated fuse (≥ %.0fV DC voltage rating) installed directly at B+.", math.Ceil(float64(series)*chem.FullChargeV*1.25)),
		BMSSpec:          bmsSpec,
		BalanceLeadCount: series + 1,
	}
}

/* Calculator — Spec-level safety findings
   Evaluates load margins, high-voltage DC shock hazards, and thermal bottlenecks. */

func buildSpecFindings(chem ChemistrySpec, series, parallel int, nomV, fullV, targetLoadA, peakLoadA, packCDRA, utilPct float64, highVoltage bool) []Finding {
	var out []Finding

	if targetLoadA > packCDRA {
		out = append(out, Finding{
			Code:     "LOAD_EXCEEDS_CDR",
			Severity: "BLOCKED",
			Category: "THERMAL",
			Title:    "Target continuous load exceeds pack cell discharge rating",
			Detail:   fmt.Sprintf("Target load %.1fA exceeds %dP pack continuous rating of %.1fA (%.1f%% utilization).", targetLoadA, parallel, packCDRA, utilPct),
			Action:   "Increase parallel count (P), select higher-CDR cells, or lower target continuous load below 80% of pack CDR.",
		})
	} else if utilPct > DefaultSafetyLimits.LoadMarginWarnPct {
		out = append(out, Finding{
			Code:     "LOAD_HIGH_UTILIZATION",
			Severity: "CAUTION",
			Category: "THERMAL",
			Title:    "Continuous load is close to cell discharge ceiling",
			Detail:   fmt.Sprintf("Target load %.1fA is %.1f%% of pack CDR (%.1fA). High heat and voltage sag are expected.", targetLoadA, utilPct, packCDRA),
			Action:   "Aim for ≤80% continuous utilization by adding parallel cells or using higher-rate cells.",
		})
	} else {
		out = append(out, Finding{
			Code:     "LOAD_MARGIN_OK",
			Severity: "PASS",
			Category: "THERMAL",
			Title:    "Cell discharge margin is healthy",
			Detail:   fmt.Sprintf("Continuous load %.1fA is %.1f%% of pack CDR (%.1fA).", targetLoadA, utilPct, packCDRA),
			Action:   "Verify BMS continuous current rating also exceeds target load with ≥25% headroom.",
		})
	}

	if peakLoadA > packCDRA*1.5 && peakLoadA > 0 {
		out = append(out, Finding{
			Code:     "PEAK_SURGE_HIGH",
			Severity: "CAUTION",
			Category: "THERMAL",
			Title:    "Peak surge current is high relative to continuous cell rating",
			Detail:   fmt.Sprintf("Peak load %.1fA is >1.5× pack continuous rating (%.1fA).", peakLoadA, packCDRA),
			Action:   "Confirm cell datasheet pulse rating, weld quality, and BMS short-circuit/peak delay threshold.",
		})
	}

	if highVoltage {
		out = append(out, Finding{
			Code:     "HIGH_VOLTAGE_DC",
			Severity: "CAUTION",
			Category: "SAFETY",
			Title:    "Elevated DC shock & arc-flash hazard (≥ 48V–50V DC)",
			Detail:   fmt.Sprintf("Pack reaches %.1fV full charge (%.1fV nominal). DC arcs sustain easily and voltages ≥50V DC pose electrocution risk.", fullV, nomV),
			Action:   "Use insulated tools, one-hand probing rule, anti-spark connectors (XT90-S or pre-charge resistor), and DC-rated fuses.",
		})
	}

	if targetLoadA > 15 {
		out = append(out, Finding{
			Code:     "NICKEL_AMPACITY_CHECK",
			Severity: "CAUTION",
			Category: "WIRING",
			Title:    "Single-layer 0.15mm pure nickel is insufficient for this load",
			Detail:   fmt.Sprintf("At %.1fA continuous, standard 0.15mm × 8mm pure nickel will heat excessively.", targetLoadA),
			Action:   "Use thicker/wider pure nickel, layered strips, or a copper-nickel sandwich / copper busbar per the Conductor recommendation.",
		})
	}

	if chem.ID == "lifepo4" {
		out = append(out, Finding{
			Code:     "LFP_TOP_BALANCE",
			Severity: "CAUTION",
			Category: "MISMATCH",
			Title:    "LiFePO4 flat voltage curve requires top-balancing",
			Detail:   "Two LiFePO4 cells both reading 3.30V can differ by 30%+ state of charge.",
			Action:   "Top-balance cells to 3.55V–3.65V and verify your BMS is specifically rated for LiFePO4 (3.65V cutoff, never 4.2V Li-ion).",
		})
	}

	_ = series
	return out
}

/* Calculator — Cell grading, ΔV gate, and balanced group binning
   Prevents parallel inrush currents and weak series groups. */

func evaluateCells(cells []CellEntry, chem ChemistrySpec, series, parallel int) (CellGradingReport, []Finding) {
	required := series * parallel
	report := CellGradingReport{
		TotalEntered:   len(cells),
		RequiredCells:  required,
		DeltaStatus:    "PENDING",
		GroupStatus:    "PENDING",
		Groups:         []SeriesGroupPlan{},
		FlaggedCellIDs: []string{},
	}

	if len(cells) == 0 {
		return report, nil
	}

	var findings []Finding
	var usable []CellEntry
	flaggedSet := map[string]bool{}

	for _, c := range cells {
		if c.Quarantined {
			report.QuarantinedCount++
			continue
		}
		outOfVoltage := c.VoltageV < chem.HardMinRejectV || c.VoltageV > chem.HardMaxRejectV
		if outOfVoltage || c.DamagedWrap {
			flaggedSet[c.ID] = true
			report.FlaggedCellIDs = append(report.FlaggedCellIDs, c.ID)
		}
		usable = append(usable, c)
	}

	report.UsableCount = len(usable)

	if len(report.FlaggedCellIDs) > 0 {
		findings = append(findings, Finding{
			Code:     "UNSAFE_CELLS_PRESENT",
			Severity: "BLOCKED",
			Category: "SAFETY",
			Title:    "Damaged or out-of-range cells are still active in the build pool",
			Detail:   fmt.Sprintf("%d active cell(s) have voltages outside %.2fV–%.2fV or torn wraps (%v).", len(report.FlaggedCellIDs), chem.HardMinRejectV, chem.HardMaxRejectV, report.FlaggedCellIDs),
			Action:   "Quarantine over-discharged/overcharged cells permanently, or rewrap torn PVC sleeves and uncheck 'Damaged Wrap' before paralleling.",
		})
	}

	if len(usable) > 0 {
		minV := usable[0].VoltageV
		maxV := usable[0].VoltageV
		sumV := 0.0
		for _, c := range usable {
			if c.VoltageV < minV {
				minV = c.VoltageV
			}
			if c.VoltageV > maxV {
				maxV = c.VoltageV
			}
			sumV += c.VoltageV
		}
		deltaV := round3(maxV - minV)
		report.MinVoltageV = round3(minV)
		report.MaxVoltageV = round3(maxV)
		report.VoltageDeltaV = deltaV
		report.AvgVoltageV = round3(sumV / float64(len(usable)))

		switch {
		case deltaV > DefaultSafetyLimits.MaxParallelDeltaBlockV:
			report.DeltaStatus = "BLOCKED"
			findings = append(findings, Finding{
				Code:     "PARALLEL_DELTA_BLOCKED",
				Severity: "BLOCKED",
				Category: "MISMATCH",
				Title:    "Cell voltage spread exceeds safe paralleling limit (> 0.10V)",
				Detail:   fmt.Sprintf("Measured ΔV is %.3fV (min %.3fV, max %.3fV). Direct paralleling risks dangerous inrush current.", deltaV, minV, maxV),
				Action:   "Charge or discharge outlier cells until all cells to be paralleled sit within 0.05V (50 mV).",
			})
		case deltaV > DefaultSafetyLimits.MaxParallelDeltaWarnV:
			report.DeltaStatus = "CAUTION"
			findings = append(findings, Finding{
				Code:     "PARALLEL_DELTA_CAUTION",
				Severity: "CAUTION",
				Category: "MISMATCH",
				Title:    "Cell voltage spread is between 0.05V and 0.10V",
				Detail:   fmt.Sprintf("Measured ΔV is %.3fV. Target ≤ 0.05V before welding parallel groups.", deltaV),
				Action:   "Balance outlier cells closer to the group average before spot welding.",
			})
		default:
			report.DeltaStatus = "SAFE"
			findings = append(findings, Finding{
				Code:     "PARALLEL_DELTA_SAFE",
				Severity: "PASS",
				Category: "MISMATCH",
				Title:    "Cell voltages are safely matched for paralleling",
				Detail:   fmt.Sprintf("Measured ΔV is %.3fV (within the 0.050V safety threshold).", deltaV),
				Action:   "Proceed with mechanical layout after verifying zero torn wraps.",
			})
		}

		// Capacity auto-binning across S series groups (greedy largest-first into smallest-sum bin).
		groups, spreadPct := assignSeriesGroups(usable, series, parallel)
		report.Groups = groups
		report.GroupSpreadPct = spreadPct

		if len(usable) >= required {
			switch {
			case spreadPct > DefaultSafetyLimits.MaxGroupSpreadBlockPct:
				report.GroupStatus = "BLOCKED"
				findings = append(findings, Finding{
					Code:     "GROUP_CAPACITY_BLOCKED",
					Severity: "BLOCKED",
					Category: "MISMATCH",
					Title:    "Series group capacity imbalance exceeds 5%",
					Detail:   fmt.Sprintf("Auto-binned series groups still vary by %.2f%%.", spreadPct),
					Action:   "Replace outlier low-capacity cells so all series groups match within 3–5%.",
				})
			case spreadPct > DefaultSafetyLimits.MaxGroupSpreadWarnPct:
				report.GroupStatus = "CAUTION"
				findings = append(findings, Finding{
					Code:     "GROUP_CAPACITY_CAUTION",
					Severity: "CAUTION",
					Category: "MISMATCH",
					Title:    "Series group capacity spread is between 3% and 5%",
					Detail:   fmt.Sprintf("Auto-binned series groups vary by %.2f%%. Tight matching improves pack longevity.", spreadPct),
					Action:   "Swap outlier cells if spare matched cells are available.",
				})
			default:
				report.GroupStatus = "SAFE"
			}
		} else {
			report.GroupStatus = "PENDING"
			findings = append(findings, Finding{
				Code:     "CELL_COUNT_SHORT",
				Severity: "CAUTION",
				Category: "MISMATCH",
				Title:    "Fewer usable cells logged than required for full pack",
				Detail:   fmt.Sprintf("Logged %d usable cell(s); %dS%dP requires %d cells.", len(usable), series, parallel, required),
				Action:   "Log remaining cells so the auto-binner can balance every series group.",
			})
		}
	}

	return report, findings
}

/* Calculator — Greedy series group capacity balancer
   Sorts cells by descending capacity and assigns each cell to the group with
   the lowest total mAh that still has room (< parallel cells). */

func assignSeriesGroups(usable []CellEntry, series, parallel int) ([]SeriesGroupPlan, float64) {
	sorted := make([]CellEntry, len(usable))
	copy(sorted, usable)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].CapacityMah == sorted[j].CapacityMah {
			return sorted[i].ID < sorted[j].ID
		}
		return sorted[i].CapacityMah > sorted[j].CapacityMah
	})

	type bin struct {
		cells []CellEntry
		total float64
	}
	bins := make([]bin, series)
	maxToPlace := series * parallel
	if len(sorted) < maxToPlace {
		maxToPlace = len(sorted)
	}

	for i := 0; i < maxToPlace; i++ {
		bestIdx := -1
		for g := 0; g < series; g++ {
			if len(bins[g].cells) >= parallel {
				continue
			}
			if bestIdx == -1 || bins[g].total < bins[bestIdx].total {
				bestIdx = g
			}
		}
		if bestIdx == -1 {
			break
		}
		bins[bestIdx].cells = append(bins[bestIdx].cells, sorted[i])
		bins[bestIdx].total += sorted[i].CapacityMah
	}

	plans := make([]SeriesGroupPlan, 0, series)
	minCap := math.MaxFloat64
	maxCap := 0.0

	for g := 0; g < series; g++ {
		ids := make([]string, 0, len(bins[g].cells))
		minV := math.MaxFloat64
		maxV := -math.MaxFloat64
		sumV := 0.0
		for _, c := range bins[g].cells {
			ids = append(ids, c.ID)
			if c.VoltageV < minV {
				minV = c.VoltageV
			}
			if c.VoltageV > maxV {
				maxV = c.VoltageV
			}
			sumV += c.VoltageV
		}
		avgV := 0.0
		deltaV := 0.0
		if len(bins[g].cells) > 0 {
			avgV = round3(sumV / float64(len(bins[g].cells)))
			deltaV = round3(maxV - minV)
		}
		status := "PENDING"
		if len(bins[g].cells) == parallel {
			if deltaV > DefaultSafetyLimits.MaxParallelDeltaBlockV {
				status = "BLOCKED"
			} else if deltaV > DefaultSafetyLimits.MaxParallelDeltaWarnV {
				status = "CAUTION"
			} else {
				status = "SAFE"
			}
			if bins[g].total < minCap {
				minCap = bins[g].total
			}
			if bins[g].total > maxCap {
				maxCap = bins[g].total
			}
		}
		plans = append(plans, SeriesGroupPlan{
			GroupIndex:       g + 1,
			CellIDs:          ids,
			TotalCapacityMah: round1(bins[g].total),
			AvgVoltageV:      avgV,
			VoltageDeltaV:    deltaV,
			Status:           status,
		})
	}

	spreadPct := 0.0
	if minCap > 0 && minCap < math.MaxFloat64 && maxCap > 0 {
		spreadPct = round2(((maxCap - minCap) / maxCap) * 100.0)
	}
	return plans, spreadPct
}

/* Calculator — Pre-plug BMS balance harness verification
   Validates every pin voltage (B1..BS relative to B-) to catch reversed polarity,
   swapped balance leads, skipped series taps, or dead shorts before plugging in. */

func evaluateHarness(readings []HarnessReading, chem ChemistrySpec, series int, refCellV float64) (HarnessCheckReport, []Finding) {
	byPin := make(map[int]*float64, len(readings))
	for _, r := range readings {
		byPin[r.PinIndex] = r.MeasuredV
	}

	tol := DefaultSafetyLimits.HarnessCellToleranceV
	pins := make([]HarnessPinCheck, 0, series)
	verifiedCount := 0
	hasErrors := false
	prevMeasured := 0.0
	prevPresent := true // B- is 0.00V reference

	for i := 1; i <= series; i++ {
		expectedCum := round2(float64(i) * refCellV)
		measured := byPin[i]
		label := fmt.Sprintf("B%d (G%d+)", i, i)
		if i == series {
			label = fmt.Sprintf("B%d (B+)", i)
		}

		check := HarnessPinCheck{
			PinIndex:           i,
			Label:              label,
			ExpectedCumulative: expectedCum,
			ExpectedStepV:      round2(refCellV),
			MeasuredV:          measured,
			Status:             "PENDING",
			Message:            fmt.Sprintf("Measure B- to B%d (expect ~%.2fV).", i, expectedCum),
		}

		if measured != nil {
			val := *measured
			if prevPresent {
				step := round3(val - prevMeasured)
				check.MeasuredStepV = &step
			}

			switch {
			case val < 0:
				check.Status = "BLOCKED"
				check.Message = fmt.Sprintf("NEGATIVE VOLTAGE (%.2fV)! Polarity reversed on B%d or B-. DO NOT PLUG INTO BMS.", val, i)
				hasErrors = true
			case prevPresent && (val-prevMeasured) <= 0.2:
				check.Status = "BLOCKED"
				check.Message = fmt.Sprintf("Step delta %.2fV is ≤0.2V! Likely swapped wire, shorted group, or duplicate tap on B%d. DO NOT PLUG INTO BMS.", val-prevMeasured, i)
				hasErrors = true
			case prevPresent && ((val-prevMeasured) < chem.HardMinRejectV || (val-prevMeasured) > chem.HardMaxRejectV):
				check.Status = "BLOCKED"
				check.Message = fmt.Sprintf("Step delta %.2fV is outside safe single-cell range (%.2fV–%.2fV). Possible skipped group or miswired tap!", val-prevMeasured, chem.HardMinRejectV, chem.HardMaxRejectV)
				hasErrors = true
			case prevPresent && math.Abs((val-prevMeasured)-refCellV) > tol:
				check.Status = "BLOCKED"
				check.Message = fmt.Sprintf("Step delta %.2fV deviates > ±%.2fV from reference cell %.2fV. Re-check group %d balance and tap.", val-prevMeasured, tol, refCellV, i)
				hasErrors = true
			case math.Abs(val-expectedCum) > tol*float64(i):
				check.Status = "CAUTION"
				check.Message = fmt.Sprintf("Cumulative %.2fV drifts slightly from %.2fV; double-check reference cell voltage.", val, expectedCum)
				verifiedCount++
			default:
				check.Status = "PASS"
				check.Message = fmt.Sprintf("Verified %.2fV (step +%.2fV).", val, val-prevMeasured)
				verifiedCount++
			}
			prevMeasured = val
			prevPresent = true
		} else {
			prevPresent = false
		}

		pins = append(pins, check)
	}

	allVerified := verifiedCount == series && !hasErrors
	status := "PENDING"
	summary := fmt.Sprintf("%d of %d balance pins verified. Keep BMS unplugged until all pins pass.", verifiedCount, series)
	var findings []Finding

	if hasErrors {
		status = "BLOCKED"
		summary = "HARNESS ERROR DETECTED — DO NOT PLUG INTO BMS until failing pin(s) are corrected and re-measured."
		findings = append(findings, Finding{
			Code:     "BMS_HARNESS_ERROR",
			Severity: "BLOCKED",
			Category: "BMS",
			Title:    "Pre-plug BMS balance harness check failed",
			Detail:   "One or more balance connector pins measured reversed polarity, shorted, skipped, or out-of-tolerance voltage.",
			Action:   "Keep BMS unplugged. Trace and fix the flagged pin wire(s) in Phase 8 and re-measure every pin.",
		})
	} else if allVerified {
		status = "PASS"
		summary = fmt.Sprintf("All %d balance pins passed ascending polarity and voltage checks. Safe to plug into BMS.", series)
		findings = append(findings, Finding{
			Code:     "BMS_HARNESS_PASS",
			Severity: "PASS",
			Category: "BMS",
			Title:    "BMS balance harness verified",
			Detail:   summary,
			Action:   "Seat the JST connector straight into the BMS and confirm P- to P+ voltage.",
		})
	}

	return HarnessCheckReport{
		ReferenceCellV: round2(refCellV),
		Pins:           pins,
		VerifiedCount:  verifiedCount,
		TotalPins:      series,
		HasErrors:      hasErrors,
		AllVerified:    allVerified,
		Status:         status,
		Summary:        summary,
	}, findings
}

/* Calculator — Phase gate rollup
   Combines user step checkmarks with hard engineering safety gates (Phase 2 & Phase 8). */

func evaluatePhases(phases []PhaseDefinition, checked map[string]bool, grading CellGradingReport, harness HarnessCheckReport) ([]PhaseStatus, int, int) {
	statuses := make([]PhaseStatus, 0, len(phases))
	totalCompleted := 0
	totalSteps := 0

	for _, ph := range phases {
		done := 0
		for _, s := range ph.Steps {
			totalSteps++
			if checked[s.ID] {
				done++
				totalCompleted++
			}
		}

		gateStatus := "PENDING"
		gateMsg := fmt.Sprintf("%d / %d steps completed", done, len(ph.Steps))

		switch ph.GateType {
		case "cell-grading":
			if len(grading.FlaggedCellIDs) > 0 || grading.DeltaStatus == "BLOCKED" || grading.GroupStatus == "BLOCKED" {
				gateStatus = "BLOCKED"
				gateMsg = "Blocked by cell grading safety gate (fix ΔV > 0.10V, unsafe cells, or >5% group spread)."
			} else if grading.DeltaStatus == "CAUTION" || grading.GroupStatus == "CAUTION" {
				gateStatus = "CAUTION"
				gateMsg = "Caution: tighten cell voltage ΔV ≤ 0.05V or group capacity spread ≤ 3% before welding."
			} else if done == len(ph.Steps) && (grading.DeltaStatus == "SAFE" || grading.TotalEntered == 0) {
				if grading.TotalEntered > 0 {
					gateStatus = "PASS"
					gateMsg = "All steps checked and cell grading gate passed."
				} else {
					gateStatus = "CAUTION"
					gateMsg = "Checklist checked, but no cell voltages logged in Cell Grading tab yet."
				}
			}
		case "harness-verify":
			if harness.HasErrors {
				gateStatus = "BLOCKED"
				gateMsg = "DO NOT PLUG INTO BMS: balance harness pin verification failed."
			} else if harness.AllVerified && done == len(ph.Steps) {
				gateStatus = "PASS"
				gateMsg = "All balance pins verified and Phase 8 complete."
			} else if harness.AllVerified {
				gateStatus = "CAUTION"
				gateMsg = "All balance pins verified; finish remaining Phase 8 checklist steps."
			} else {
				gateStatus = "PENDING"
				gateMsg = fmt.Sprintf("Harness gate: %d / %d pins verified.", harness.VerifiedCount, harness.TotalPins)
			}
		default:
			if done == len(ph.Steps) {
				gateStatus = "PASS"
				gateMsg = "All phase checks complete."
			}
		}

		statuses = append(statuses, PhaseStatus{
			PhaseID:        ph.ID,
			Number:         ph.Number,
			CompletedSteps: done,
			TotalSteps:     len(ph.Steps),
			GateStatus:     gateStatus,
			GateMessage:    gateMsg,
		})
	}

	return statuses, totalCompleted, totalSteps
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
