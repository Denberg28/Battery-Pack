package domain

/* Safety — Mismatch thresholds
   Authoritative electrical safety thresholds used across cell grading,
   group balancing, high-voltage warnings, and BMS harness verification.
   Edit carefully and rerun `go test ./internal/domain/...` after any change. */

var DefaultSafetyLimits = SafetyLimits{
	MaxParallelDeltaWarnV:  0.05, // Volts: <= 50 mV is safe to parallel without excessive inrush
	MaxParallelDeltaBlockV: 0.10, // Volts: > 100 mV blocks parallel assembly due to surge heat risk
	MaxGroupSpreadWarnPct:  3.0,  // Percent: warn when weakest vs strongest series group diverges > 3%
	MaxGroupSpreadBlockPct: 5.0,  // Percent: block when series group capacity spread exceeds 5%
	HighVoltageThresholdV:  48.0, // Volts DC: >= 48V nominal / >= 50V full triggers DC shock precautions
	LoadMarginWarnPct:      80.0, // Percent: warn when continuous load exceeds 80% of pack CDR
	HarnessCellToleranceV:  0.15, // Volts: per-tap multimeter tolerance during pre-plug BMS check
}

/* Safety — Chemistry definitions
   Authoritative per-cell voltage limits (Volts). Never mix chemistries or use
   a Li-ion BMS on a LiFePO4 pack (4.2V cutoff destroys 3.65V LiFePO4 cells). */

func Chemistries() []ChemistrySpec {
	return []ChemistrySpec{
		{
			ID:             "li-ion",
			Name:           "Li-ion NMC / NCA (3.6V–3.7V)",
			NominalV:       3.6,
			FullChargeV:    4.2,
			CutoffV:        2.8,
			HardMinRejectV: 2.5,
			HardMaxRejectV: 4.25,
			StorageV:       3.7,
			Guidance:       "Standard 18650/21700 chemistry. Quarantine any cell below 2.50V (copper dendrite risk) or above 4.25V. Never use a LiFePO4 charger or BMS interchangeably.",
		},
		{
			ID:             "lifepo4",
			Name:           "LiFePO4 / LFP (3.2V)",
			NominalV:       3.2,
			FullChargeV:    3.65,
			CutoffV:        2.5,
			HardMinRejectV: 2.2,
			HardMaxRejectV: 3.70,
			StorageV:       3.3,
			Guidance:       "Flat voltage curve between 20% and 80% SoC—always top-balance parallel groups at ~3.55V–3.65V before final assembly. Requires a dedicated LiFePO4 BMS (3.65V cutoff).",
		},
		{
			ID:             "lto",
			Name:           "LTO Lithium Titanate (2.4V)",
			NominalV:       2.4,
			FullChargeV:    2.8,
			CutoffV:        1.5,
			HardMinRejectV: 1.4,
			HardMaxRejectV: 2.85,
			StorageV:       2.4,
			Guidance:       "High-cycle, low-resistance chemistry. Requires an LTO-specific BMS and charger rated for 2.8V/cell maximum.",
		},
	}
}

func FindChemistry(id string) (ChemistrySpec, bool) {
	for _, c := range Chemistries() {
		if c.ID == id {
			return c, true
		}
	}
	return ChemistrySpec{}, false
}

/* Guide — Cell form factor presets
   Default capacity (mAh) and continuous discharge (A) hints when starting a new pack. */

func CellFormats() []CellFormatSpec {
	return []CellFormatSpec{
		{ID: "18650", Name: "18650 Cylindrical", DefaultMah: 3000, DefaultDischarge: 10, Notes: "18mm × 65mm. Always install 18650 barley/fish paper insulator rings on positive terminals."},
		{ID: "21700", Name: "21700 Cylindrical", DefaultMah: 4500, DefaultDischarge: 15, Notes: "21mm × 70mm. Higher current density—verify nickel strip ampacity carefully."},
		{ID: "32700", Name: "32700 Cylindrical (LFP)", DefaultMah: 6000, DefaultDischarge: 18, Notes: "32mm × 70mm. Common for LiFePO4; ensure bolted or heavy-gauge pure nickel/copper busbars."},
		{ID: "prismatic", Name: "Prismatic Bolt-Terminal", DefaultMah: 50000, DefaultDischarge: 50, Notes: "Use torque-limited insulated wrenches, flexible braided/laminated copper busbars, and rigid cell compression."},
	}
}

/* Safety — Conductor sizing tables
   Conservative continuous ampacity ratings for pure nickel strip (99.6% Ni,
   NOT nickel-plated steel) and flexible 200°C silicone-insulated copper wire. */

type NickelRule struct {
	MaxCurrentA float64
	Spec        string
	Note        string
}

var NickelSizingTable = []NickelRule{
	{MaxCurrentA: 8, Spec: "0.15mm × 8mm Pure Nickel (single layer)", Note: "Verify 99.6% pure nickel with spark/saltwater test. Reject nickel-plated steel."},
	{MaxCurrentA: 15, Spec: "0.20mm × 8mm Pure Nickel (single layer) or 0.15mm × 10mm", Note: "Confirm spot welder achieves solid nuggets that tear the strip on pull-test."},
	{MaxCurrentA: 25, Spec: "0.20mm × 10mm Pure Nickel (double-layer or ladder) or 0.10mm Copper + 0.10mm Nickel sandwich", Note: "Standard single 0.15mm nickel will overheat above ~10–15A continuous."},
	{MaxCurrentA: 45, Spec: "0.15mm–0.20mm Copper-Nickel Sandwich or Solid Copper Busbar with Nickel Tabs", Note: "Pure nickel alone has too much resistance at this current—use copper current carriers."},
	{MaxCurrentA: 1000, Spec: "Dedicated Copper Busbars (≥ 1.0mm thick) / Bolted Laminated Busbars", Note: "Do not rely on thin nickel strips for >45A continuous; use engineered copper busbars with thermal clearance."},
}

type WireAWGRule struct {
	MaxCurrentA float64
	AWG         string
	Note        string
}

var WireAWGTable = []WireAWGRule{
	{MaxCurrentA: 10, AWG: "16 AWG Silicone Copper", Note: "Keep main lead runs short and strain-relieved."},
	{MaxCurrentA: 20, AWG: "14 AWG Silicone Copper", Note: "Good for light packs; inspect connector rating (e.g. XT60)."},
	{MaxCurrentA: 35, AWG: "12 AWG Silicone Copper", Note: "Pair with XT60/Anderson Powerpole ≥45A rated connectors."},
	{MaxCurrentA: 55, AWG: "10 AWG Silicone Copper", Note: "Pair with XT90 / XT90-S anti-spark connector for packs ≥48V."},
	{MaxCurrentA: 85, AWG: "8 AWG Silicone Copper", Note: "Use proper hydraulic/ratcheting crimps and anti-spark connectors."},
	{MaxCurrentA: 130, AWG: "6 AWG Silicone Copper", Note: "Keep leads equal length and mechanically anchored against vibration."},
	{MaxCurrentA: 1000, AWG: "4 AWG (or dual parallel 6 AWG) Silicone Copper", Note: "Verify lug torque, thermal rise under load, and Class T / ANL high-interrupt fuse."},
}

/* Guide — Assembly phases
   Nine sequential build stages designed to prevent the highest-frequency DIY
   lithium battery pack assembly errors. Step IDs are stable keys persisted in
   Project.CheckedSteps; do not rename existing IDs without a migration plan. */

func AssemblyPhases() []PhaseDefinition {
	return []PhaseDefinition{
		{
			ID:           "phase-1-safety",
			Number:       1,
			Title:        "Workspace, PPE & Fire Safety Setup",
			Summary:      "Eliminate stray conductors and establish fire containment before unwrapping a single cell.",
			ErrorTags:    []string{"SHORT", "SAFETY", "THERMAL"},
			GateType:     "checklist",
			GateLabel:    "All safety prep checks confirmed",
			RecoveryNote: "If a cell begins hissing, heating rapidly, or venting smoke, do NOT breathe fumes and do NOT touch bare-handed. Move outdoors with non-conductive tongs if safe, isolate on a fireproof surface, and keep clear.",
			Steps: []PhaseStep{
				{ID: "p1-clear-bench", Title: "Clear conductive clutter from bench", Action: "Remove loose screws, solder clippings, metal rulers, keys, and tools from the work surface; work on a dry silicone or wooden mat.", ErrorPrevented: "Accidental dead short across exposed cell terminals or busbars.", Critical: true},
				{ID: "p1-remove-jewelry", Title: "Remove rings, watches, and metal bracelets", Action: "Take off all conductive jewelry on hands and wrists before touching cells.", ErrorPrevented: "Severe ring-burn short circuit across pack terminals.", Critical: true},
				{ID: "p1-ppe-containment", Title: "Stage safety glasses and fire-safe containment", Action: "Wear eye protection during spot welding and soldering. Keep a metal bucket with dry sand or outdoor concrete escape path nearby.", ErrorPrevented: "Eye injury from weld sparks and uncontrolled indoor thermal runaway.", Critical: true},
				{ID: "p1-insulated-tools", Title: "Tape tool shafts and confirm multimeter health", Action: "Wrap metal plier/wrench shafts with electrical tape where appropriate. Verify multimeter DC voltage accuracy on a known reference.", ErrorPrevented: "Bridge shorts with metal tools and false voltage readings from a low-battery meter.", Critical: false},
			},
		},
		{
			ID:           "phase-2-grading",
			Number:       2,
			Title:        "Cell Inspection, Grading & Voltage Matching",
			Summary:      "Reject damaged or over-discharged cells, balance voltages within 50 mV before paralleling, and equalize series group capacities.",
			ErrorTags:    []string{"MISMATCH", "ISOLATION", "SAFETY"},
			GateType:     "cell-grading",
			GateLabel:    "Cell ΔV ≤ 0.05V (hard block > 0.10V), no unquarantined damaged cells, series group spread ≤ 5%",
			RecoveryNote: "If ΔV exceeds 0.05V, charge/discharge outliers individually (or balance through a power resistor, never direct-short high-delta cells) until all cells in a parallel group match within 0.05V. Permanently recycle dented, rusty, or <2.5V Li-ion cells.",
			Steps: []PhaseStep{
				{ID: "p2-visual-inspect", Title: "Inspect every cell sleeve, crimp, and vent", Action: "Check every cell for dents, rust, electrolyte smell, or nicked PVC wraps—especially around the positive shoulder. Rewrap any torn sleeve immediately.", ErrorPrevented: "Can-to-strip short circuits caused by torn wraps near the positive terminal.", Critical: true},
				{ID: "p2-measure-voltage", Title: "Measure and log open-circuit voltage of every cell", Action: "Enter measured voltages in the Cell Grading tab. Quarantine any cell outside the chemistry's safe window.", ErrorPrevented: "Hidden dead cells or internal copper dendrites causing self-discharge and fire.", Critical: true},
				{ID: "p2-match-delta", Title: "Match parallel group voltages within 0.05V (50 mV)", Action: "Verify ΔV across cells to be paralleled is ≤ 0.05V (never parallel cells > 0.10V apart).", ErrorPrevented: "Uncontrolled parallel inrush current overheating cells during assembly.", Critical: true},
				{ID: "p2-balance-groups", Title: "Balance series group capacities (≤ 3% target)", Action: "Use the Cell Grading auto-binner so every series group has nearly identical total mAh and similar internal resistance.", ErrorPrevented: "Weak series group hitting low/high voltage cutoff prematurely and accelerating degradation.", Critical: false},
			},
		},
		{
			ID:           "phase-3-layout",
			Number:       3,
			Title:        "Mechanical Layout, Holders & Polarity Verification",
			Summary:      "Assemble cell holders in serpentine alternating polarity and double-check every single cell orientation before welding.",
			ErrorTags:    []string{"POLARITY", "SHORT", "ISOLATION"},
			GateType:     "checklist",
			GateLabel:    "Every cell polarity verified against Top & Bottom SVG diagram",
			RecoveryNote: "Never try to fix a reversed cell after welding by cutting around it while live. Carefully remove the affected parallel strip, correct the cell orientation, inspect the wrap and insulator ring, and re-verify voltages.",
			Steps: []PhaseStep{
				{ID: "p3-holders", Title: "Seat cells in plastic spacers/holders", Action: "Use interlocking ABS/PC cell holders instead of hot-gluing bare cans together so cells have vibration clearance and heat isolation.", ErrorPrevented: "Chafed cell wraps rubbing can-to-can and causing delayed internal pack shorts.", Critical: true},
				{ID: "p3-serpentine-polarity", Title: "Verify alternating + / - serpentine group orientation", Action: "Match your physical cell arrangement to the Pack Diagram tab. Confirm every cell inside a parallel group faces the SAME direction, and adjacent series groups alternate.", ErrorPrevented: "Single reversed cell creating a dead short inside a parallel group.", Critical: true},
				{ID: "p3-mark-groups", Title: "Mark B-, B+, and group numbers directly on the frame", Action: "Use a paint marker or tape labels on the holder perimeter for B-, G1..GS, and B+ on BOTH top and bottom faces.", ErrorPrevented: "Flipping the pack over and losing orientation during bottom-side welding.", Critical: true},
				{ID: "p3-verify-before-lock", Title: "Perform a two-pass visual polarity audit", Action: "Scan every positive button/crimp in each group, then count cells per group before snapping the top holder frame on.", ErrorPrevented: "Missed inverted cell hidden once nickel strips are placed.", Critical: true},
			},
		},
		{
			ID:           "phase-4-insulation",
			Number:       4,
			Title:        "Positive Terminal Insulator Rings & Inter-Group Isolation",
			Summary:      "Add physical dielectric barriers at the highest-risk short-circuit points before any nickel touches the pack.",
			ErrorTags:    []string{"ISOLATION", "SHORT"},
			GateType:     "checklist",
			GateLabel:    "All positive shoulders ringed and series boundaries insulated",
			RecoveryNote: "If an insulator ring peels or chars during welding, stop immediately, peel off the damaged ring, inspect the PVC wrap underneath for melt-through, rewrap if compromised, and apply a fresh barley paper ring.",
			Steps: []PhaseStep{
				{ID: "p4-insulator-rings", Title: "Apply adhesive barley/fish paper rings on EVERY positive terminal", Action: "Press a fresh paper insulator ring concentrically onto every positive cell shoulder (even if a thin factory ring exists).", ErrorPrevented: "Spot-welded positive nickel strip biting through thin PVC wrap into the negative outer can rim (#1 DIY short).", Critical: true},
				{ID: "p4-group-barriers", Title: "Place fish paper strips between adjacent series groups", Action: "Line the valley between adjacent series groups where nickel bridges cross and where cell walls sit closest.", ErrorPrevented: "Series-to-series short circuit if vibration or weld heat softens cell sleeves.", Critical: true},
				{ID: "p4-edge-clearance", Title: "Confirm zero exposed metal overhangs", Action: "Ensure nickel strips will never wrap over sharp holder edges or overhang the positive shoulder bevel.", ErrorPrevented: "Slow vibration wear causing a sudden full-pack short weeks after assembly.", Critical: false},
			},
		},
		{
			ID:           "phase-5-welding",
			Number:       5,
			Title:        "Spot Welding Parallel Strips & Series Bridges",
			Summary:      "Verify pure nickel strip quality, dial in welder energy on scrap, and double-check Top vs. Bottom views before every weld.",
			ErrorTags:    []string{"SHORT", "THERMAL", "WIRING", "POLARITY"},
			GateType:     "checklist",
			GateLabel:    "Pure nickel verified, pull-test passed, and Top/Bottom connections audited",
			RecoveryNote: "If a nickel strip accidentally bridges two wrong terminals and sparks, pull it free immediately with insulated pliers, let the cells cool, measure voltages, and inspect wraps before resuming. Never weld over a scorched terminal without cleaning and checking cell health.",
			Steps: []PhaseStep{
				{ID: "p5-verify-nickel", Title: "Verify pure nickel (reject nickel-plated steel)", Action: "Grind a test piece or soak a scratched scrap in saltwater overnight: pure nickel gives minimal/no bright sparks and does not rust. Confirm strip matches the calculator's ampacity spec.", ErrorPrevented: "High-resistance steel strips overheating, melting wraps, and causing pack fire under load.", Critical: true},
				{ID: "p5-test-welds", Title: "Dial in spot welder on scrap strip and pull-test", Action: "Perform test welds on a dead scrap cell or nickel scrap; a proper weld tears holes in the nickel strip when peeled with pliers rather than popping cleanly off. Never solder directly to lithium cell cans.", ErrorPrevented: "Cold welds causing arcing/hotspots, or blown-through cell cans leaking electrolyte.", Critical: true},
				{ID: "p5-weld-top", Title: "Weld TOP side strips following the TOP diagram", Action: "Place one strip at a time—never lay loose strips across multiple groups. Weld 4–6 clean spots per terminal, avoiding the exact center of the negative base and positive vent.", ErrorPrevented: "Dropping loose nickel across series groups and damaging internal cell vents.", Critical: true},
				{ID: "p5-weld-bottom", Title: "Flip pack, switch diagram to BOTTOM view, and weld remaining bridges", Action: "Toggle the Pack Diagram to 'Bottom Side' before laying a single strip. Verify each series bridge connects ONLY the negative of Group N to the positive of Group N+1.", ErrorPrevented: "Mirror-image flip error shorting a series group or breaking the serpentine chain.", Critical: true},
			},
		},
		{
			ID:           "phase-6-power-leads",
			Number:       6,
			Title:        "Main Power Leads, Busbars, Strain Relief & Main Fuse",
			Summary:      "Attach properly sized main conductors, insulate every crossing, and install overcurrent protection close to B+.",
			ErrorTags:    []string{"WIRING", "THERMAL", "SHORT", "ISOLATION"},
			GateType:     "checklist",
			GateLabel:    "Main AWG, fuse, and insulated lead routing confirmed",
			RecoveryNote: "If a solder joint requires more than ~3 seconds of iron contact on a strip attached to a cell, stop and let it cool—pre-tin wires and solder onto an extended nickel/copper tab lifted off the cell face.",
			Steps: []PhaseStep{
				{ID: "p6-pre-tin-off-cell", Title: "Pre-tin leads and solder onto tabs away from cell cans", Action: "Use the recommended silicone copper AWG. Fold a nickel/copper tab slightly away from the cell with fish paper beneath it while soldering so heat does not soak into the cell.", ErrorPrevented: "Heat-damaged cell separators and melted seals during heavy-gauge soldering.", Critical: true},
				{ID: "p6-main-fuse", Title: "Install main inline fuse near B+", Action: "Place a properly rated DC fuse (per calculator recommendation) as close to the pack B+ take-off as mechanically feasible.", ErrorPrevented: "Catastrophic wire melt or fire if downstream load/controller dead-shorts.", Critical: true},
				{ID: "p6-insulate-crossings", Title: "Add fish paper + Kapton tape under all crossing leads", Action: "Never route a main negative wire directly over a positive busbar without at least two layers of fish paper/Kapton barrier and mechanical zip-tie/tape strain relief.", ErrorPrevented: "Wire insulation cold-flow/chafing shorting main pack rails.", Critical: true},
			},
		},
		{
			ID:           "phase-7-bms-wiring",
			Number:       7,
			Title:        "BMS Mounting & Balance Lead Wiring (Harness Unplugged)",
			Summary:      "Keep the BMS balance plug DISCONNECTED while soldering B- first and routing balance taps in strict ascending order.",
			ErrorTags:    []string{"BMS", "WIRING", "POLARITY", "ISOLATION"},
			GateType:     "checklist",
			GateLabel:    "BMS mounted on insulation; harness soldered while unplugged",
			RecoveryNote: "NEVER unplug/replug a miswired harness repeatedly to 'test' a BMS—one reversed tap can permanently destroy the BMS balancing MOSFETs. Always verify all pins with a multimeter in Phase 8 first.",
			Steps: []PhaseStep{
				{ID: "p7-unplug-harness", Title: "Confirm BMS balance connector is UNPLUGGED", Action: "Physically detach the white JST balance harness from the BMS PCB before stripping or soldering any balance wire.", ErrorPrevented: "Instant BMS chip destruction from partial/transient balance lead connections.", Critical: true},
				{ID: "p7-mount-bms", Title: "Mount BMS over a solid fish paper insulating pad", Action: "Place a thick fish paper sheet between the pack cells/nickel strips and the back of the BMS PCB, then secure with Kapton/fiberglass tape.", ErrorPrevented: "Sharp BMS solder legs piercing cell wraps and shorting to the pack.", Critical: true},
				{ID: "p7-solder-bminus", Title: "Solder heavy BMS B- lead to pack main negative first", Action: "Connect the BMS B- wire to the pack's Group 1 negative busbar using short, symmetric distribution across the busbar.", ErrorPrevented: "Floating BMS ground reference and uneven current sharing across Group 1.", Critical: true},
				{ID: "p7-solder-balance-order", Title: "Solder balance leads in strict order: B-, B1, B2 ... BS", Action: "Start with black (B-) on Group 1 negative, then B1 on Group 1 positive, B2 on Group 2 positive, up to BS on pack B+. Tape unused wire tips while working so loose ends cannot brush metal.", ErrorPrevented: "Swapped balance leads or loose flying leads sparking against nickel strips.", Critical: true},
			},
		},
		{
			ID:           "phase-8-harness-verify",
			Number:       8,
			Title:        "Pre-Plug Multimeter Verification Gate (Mandatory)",
			Summary:      "Probe every pin on the unplugged JST balance connector and validate exact stepping voltages before plugging into the BMS.",
			ErrorTags:    []string{"BMS", "POLARITY", "WIRING", "SHORT"},
			GateType:     "harness-verify",
			GateLabel:    "All S balance pins measured and verified within tolerance with positive polarity",
			RecoveryNote: "If ANY pin reads negative, zero, double-voltage, or out of sequence: DO NOT PLUG IN THE BMS. Trace that wire back to its solder joint, fix the tap point, and re-measure every pin from B- to BS.",
			Steps: []PhaseStep{
				{ID: "p8-probe-pins", Title: "Measure every balance pin relative to B- (black probe on B-)", Action: "Keep the black multimeter probe on the B- pin of the unplugged JST connector. Carefully touch the red probe to B1, B2, ... BS without bridging adjacent pins, and enter each voltage in the verification gate below.", ErrorPrevented: "Plugging a reversed, skipped, or shorted harness into a live BMS.", Critical: true},
				{ID: "p8-confirm-gate-pass", Title: "Confirm gate shows ALL PINS PASS before plugging in", Action: "Only after every single pin turns green (correct step delta and cumulative voltage), plug the JST harness firmly and straight into the BMS.", ErrorPrevented: "Letting the magic smoke out of a new BMS on first connection.", Critical: true},
				{ID: "p8-verify-p-output", Title: "Verify P- to P+ output voltage matches B- to B+", Action: "Measure pack output at the main discharge connector (P- to P+). If 0V or low, briefly connect the correct charger to wake the BMS, then re-verify.", ErrorPrevented: "Undetected blown BMS FET or unseated balance plug before sealing the pack.", Critical: true},
			},
		},
		{
			ID:           "phase-9-final-wrap",
			Number:       9,
			Title:        "Final Insulation, Shrink Wrap, Testing & Labeling",
			Summary:      "Encase all live metal in dielectric armor, apply controlled heat shrink, verify charge/discharge behavior, and label the pack.",
			ErrorTags:    []string{"ISOLATION", "SAFETY", "THERMAL"},
			GateType:     "checklist",
			GateLabel:    "Pack armored, tested under monitored load, and permanently labeled",
			RecoveryNote: "If any section of the pack becomes noticeably warm (>45°C) while sitting idle or under light load, disconnect immediately, move to a fire-safe area, and open the wrap to diagnose a parasitic short or failing cell.",
			Steps: []PhaseStep{
				{ID: "p9-fish-paper-armor", Title: "Wrap all exposed busbars and pack faces in fish paper", Action: "Cover both top and bottom weld planes and all four sides with barley/fish paper or FR4/G10 epoxy fiberglass sheet, secured with filament/Kapton tape.", ErrorPrevented: "Sharp nickel corners puncturing PVC heat shrink when bumped or mounted.", Critical: true},
				{ID: "p9-shrink-wrap", Title: "Seal ends and apply PVC heat shrink with gentle sweeping heat", Action: "Seal moisture entry paths with silicone/end caps where needed. Keep the heat gun moving steadily—never hold high heat on one spot over a cell.", ErrorPrevented: "Moisture ingress corrosion or overheating cells with a heat gun.", Critical: true},
				{ID: "p9-bench-test", Title: "Run supervised initial charge and light discharge check", Action: "Charge with the chemistry-matched charger on a non-flammable surface while checking pack temperature by hand/IR thermometer. Confirm full-charge cutoff matches spec.", ErrorPrevented: "Unattended first-charge failures or mismatched charger overvoltage.", Critical: true},
				{ID: "p9-label-pack", Title: "Apply permanent pack specification label", Action: "Label the finished pack with Chemistry, S×P config, Nominal/Max Charge Voltage, Max Continuous Current, BMS spec, and Build Date.", ErrorPrevented: "Future user grabbing the wrong charger (e.g., 54.6V Li-ion charger on a 42V pack).", Critical: false},
			},
		},
	}
}

/* Guide — Common assembly errors
   Quick-reference troubleshooting catalog covering the top real-world DIY
   battery assembly mistakes (r/diybattery failure patterns). */

func CommonErrors() []ErrorReference {
	return []ErrorReference{
		{
			ID:         "err-can-rim-short",
			Title:      "Dead Short Across Positive Terminal & Negative Can Rim",
			Severity:   "CRITICAL",
			Tags:       []string{"SHORT", "ISOLATION"},
			Symptom:    "Sudden violent spark, glowing red nickel strip, or melted PVC wrap right at the positive shoulder of a cylindrical cell.",
			RootCause:  "On 18650/21700 cells, the entire outer metal casing—including the crimped rim 1 mm away from the positive button—is NEGATIVE. Spot welding without an adhesive barley/fish paper insulator ring melts the thin factory wrap and shorts the positive strip to the negative rim.",
			Prevention: "Inspect every wrap before building and apply a fresh adhesive barley/fish paper insulator ring onto EVERY positive terminal shoulder before laying any nickel.",
			Recovery:   "Pull the shorted strip off immediately with insulated pliers. Let the cell cool outdoors/safely, measure voltage, check for heat damage, and replace the cell if it vented, dropped voltage abnormally, or scorched.",
		},
		{
			ID:         "err-reversed-cell",
			Title:      "Single Reversed Cell Inside a Parallel Group",
			Severity:   "CRITICAL",
			Tags:       []string{"POLARITY", "SHORT"},
			Symptom:    "Immediate heavy arcing when welding a parallel strip, rapidly heating cells, or a parallel group reading ~0V.",
			RootCause:  "One cell inserted upside-down inside a parallel group puts two cells in a direct 0-ohm closed loop (+ to - and - to +).",
			Prevention: "Use cell holders, follow the Pack Diagram tab, and perform a dedicated two-pass visual polarity check on all cells before placing nickel.",
			Recovery:   "Cut/peel the parallel nickel strip immediately with insulated side-cutters. Isolate all cells in that group, monitor temperature for 30+ minutes, and discard any cell that overheated or dropped below safe cutoff.",
		},
		{
			ID:         "err-parallel-inrush",
			Title:      "Paralleling Unbalanced Cells (High ΔV Inrush Current)",
			Severity:   "HIGH",
			Tags:       []string{"MISMATCH", "THERMAL"},
			Symptom:    "Cells warm up right after welding parallel strips, or low-voltage cells receive uncontrolled multi-amp charging spikes exceeding their charge rating.",
			RootCause:  "Connecting a 4.1V cell directly in parallel with a 3.3V cell forces huge equalizing current limited only by internal milliohms.",
			Prevention: "Log every cell voltage in the Cell Grading tab and enforce ΔV ≤ 0.05V (never > 0.10V) before connecting cells in parallel.",
			Recovery:   "Separate unbalanced groups immediately if still safe. Charge or discharge cells individually to a common voltage (e.g. 3.60V–3.70V for Li-ion) before re-paralleling.",
		},
		{
			ID:         "err-bottom-flip",
			Title:      "Mirror-Image Wiring Mistake After Flipping Pack to Bottom Side",
			Severity:   "CRITICAL",
			Tags:       []string{"POLARITY", "WIRING", "SHORT"},
			Symptom:    "Pack dead-shorts when welding the last bridge on the bottom side, or total pack voltage is lower than expected (missing series groups).",
			RootCause:  "Flipping a pack upside-down mirrors left-to-right orientation; welding from memory accidentally bridges across two groups already connected on top.",
			Prevention: "Mark B-, G1..GS, and B+ on BOTH sides of the holder, and switch the Pack Diagram tab to 'Bottom Side' view before placing bottom strips.",
			Recovery:   "Stop welding immediately, compare every physical strip against the Top and Bottom diagrams, remove the misplaced bridge cleanly, and test group voltages.",
		},
		{
			ID:         "err-steel-strip",
			Title:      "Using Nickel-Plated Steel Instead of Pure Nickel",
			Severity:   "HIGH",
			Tags:       []string{"THERMAL", "WIRING"},
			Symptom:    "Large voltage sag under load, hot spots melting PVC wraps, or rusted strips after months of service.",
			RootCause:  "Counterfeit 'pure nickel' rolls are often nickel-plated steel, which has ~3× higher electrical resistance than 99.6% pure nickel.",
			Prevention: "Always grind-spark test (bright orange sparks = steel) or scratch-and-saltwater test (rust = steel) every new roll, and follow the ampacity calculator.",
			Recovery:   "Do not cover steel strips with shrink wrap and hope for the best. Strip and rebuild with verified pure nickel or copper-nickel sandwich busbars.",
		},
		{
			ID:         "err-bms-harness-order",
			Title:      "Miswired or Live-Soldered BMS Balance Harness",
			Severity:   "HIGH",
			Tags:       []string{"BMS", "WIRING", "POLARITY"},
			Symptom:    "BMS pops/smokes immediately when plugged in, shows wrong cell counts/voltages, or refuses to enable output.",
			RootCause:  "Soldering wires while plugged into the BMS, skipping B-, swapping two adjacent balance taps, or connecting a LiFePO4 pack to a Li-ion BMS.",
			Prevention: "Always unplug the JST harness before soldering, wire strictly B- → B1 → ... → BS, and pass the mandatory Phase 8 Multimeter Verification Gate before plugging in.",
			Recovery:   "Unplug immediately. Re-verify every pin voltage on the harness against the Phase 8 table. Replace the BMS if any balance resistor or IC scorched.",
		},
		{
			ID:         "err-direct-soldering",
			Title:      "Soldering Directly Onto Lithium Cell Terminals",
			Severity:   "HIGH",
			Tags:       []string{"THERMAL", "SAFETY"},
			Symptom:    "Melted plastic insulator gaskets, permanent high self-discharge, reduced capacity, or premature cell failure.",
			RootCause:  "Prolonged soldering iron heat conducts directly into the cell jellyroll and positive vent seal, degrading internal separators.",
			Prevention: "Spot weld pure nickel strips onto cells; solder main power leads and balance wires onto nickel/copper tabs folded away from the cell with fish paper beneath.",
			Recovery:   "Monitor any overheated cell for self-discharge over 7 days before including it in a pack; replace if voltage drops noticeably faster than peers.",
		},
		{
			ID:         "err-chafing-isolation",
			Title:      "Insufficient Inter-Group Isolation & Wire Chafing",
			Severity:   "HIGH",
			Tags:       []string{"ISOLATION", "SHORT"},
			Symptom:    "Pack works on the bench, then randomly shorts or catches fire weeks later after vibration in an e-bike, scooter, or portable enclosure.",
			RootCause:  "Balance or main wires routed directly across sharp nickel edges or opposite-polarity busbars without fish paper barriers or strain relief.",
			Prevention: "Line every wire crossover and pack face with barley/fish paper or FR4 sheet, secure leads with Kapton/filament tape, and immobilize the finished pack inside its enclosure.",
			Recovery:   "Open the outer shrink wrap, replace any nicked wire completely, add proper dielectric layers, and re-verify insulation before re-wrapping.",
		},
	}
}

func BuildCatalog() Catalog {
	return Catalog{
		Chemistries:  Chemistries(),
		CellFormats:  CellFormats(),
		SafetyLimits: DefaultSafetyLimits,
		Phases:       AssemblyPhases(),
		CommonErrors: CommonErrors(),
	}
}
