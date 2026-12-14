/* Diagram — Layout geometry
   Authoritative SVG coordinate constants and colors for serpentine SxP pack
   schematics. Edit cellW/cellH/groupGap to adjust visual density; rerun
   `node --test web/tests/*.test.mjs` after geometry changes. */

export const DIAGRAM_CONFIG = {
  cellRadius: 15,
  cellPitchY: 38,
  groupPitchX: 68,
  marginX: 54,
  marginTop: 78,
  marginBottom: 68,
  maxRenderParallel: 10,
  colors: {
    posFill: "#c42829",
    posRing: "#2f7d4d",
    negFill: "#2b3441",
    stripFill: "rgba(130, 145, 162, 0.35)",
    stripStroke: "#4d5a69",
    bridgeStroke: "#1f2937",
    isoStroke: "#2f7d4d",
    bmsFill: "#18589c",
    bmsActive: "#c42829",
  },
};

/* Diagram — Pure serpentine topology model
   Computes exact visible polarity and series bridge connections for either
   "top" or "bottom" (flipped left-to-right) inspection so builders never
   accidentally mirror-short the bottom face. */

export function computePackLayout(spec, side = "top", referenceCellV = 3.7) {
  const series = Math.max(1, Math.min(32, Number(spec?.series) || 1));
  const parallel = Math.max(1, Math.min(30, Number(spec?.parallel) || 1));
  const isBottom = side === "bottom";

  // On Top side: Group 1 faces NEGATIVE up (B- take-off on top), Group 2 faces POSITIVE up, etc.
  // Flipping left-to-right to Bottom side reverses column order AND flips every cell terminal polarity.
  const groups = [];
  for (let col = 0; col < series; col++) {
    const groupIndex = isBottom ? series - col : col + 1;
    const topPolarity = groupIndex % 2 === 1 ? "-" : "+";
    const visiblePolarity = isBottom ? (topPolarity === "+" ? "-" : "+") : topPolarity;

    groups.push({
      col,
      groupIndex,
      visiblePolarity,
      isBMinusSide: groupIndex === 1 && visiblePolarity === "-",
      isBPlusSide: groupIndex === series && visiblePolarity === "+",
    });
  }

  // Series bridges:
  // G1(+) -> G2(-) sits on BOTTOM side (since G1 top is '-', G1 bottom is '+', G2 bottom is '-').
  // G2(+) -> G3(-) sits on TOP side (since G2 top is '+', G3 top is '-').
  // General rule: bridge G(k) -> G(k+1) sits on BOTTOM when k is odd, TOP when k is even.
  const bridges = [];
  for (let k = 1; k < series; k++) {
    const bridgeSide = k % 2 === 1 ? "bottom" : "top";
    if (bridgeSide !== side) continue;
    const fromGroup = groups.find((g) => g.groupIndex === k);
    const toGroup = groups.find((g) => g.groupIndex === k + 1);
    if (fromGroup && toGroup) {
      bridges.push({
        fromGroup: k,
        toGroup: k + 1,
        fromCol: fromGroup.col,
        toCol: toGroup.col,
        tapLabel: `B${k}`,
        expectedV: Number((k * referenceCellV).toFixed(2)),
      });
    }
  }

  // Complete BMS balance tap list (B- plus B1..BS)
  const taps = [
    {
      pinIndex: 0,
      label: "B-",
      location: "G1 Negative (-)",
      side: "top",
      groupIndex: 1,
      expectedV: 0,
    },
  ];
  for (let k = 1; k <= series; k++) {
    const tapSide = k === series ? (series % 2 === 1 ? "bottom" : "top") : (k % 2 === 1 ? "bottom" : "top");
    taps.push({
      pinIndex: k,
      label: k === series ? `B${k} (B+)` : `B${k}`,
      location: k === series ? `G${k} Positive (+) — Main B+` : `Bridge G${k}(+) ↔ G${k + 1}(-)`,
      side: tapSide,
      groupIndex: k,
      expectedV: Number((k * referenceCellV).toFixed(2)),
    });
  }

  return { series, parallel, side, groups, bridges, taps };
}

/* Diagram — SVG renderer
   Produces a crisp, accessible inline SVG showing cells, positive insulator rings,
   inter-group fish paper barriers, pure nickel strips, main take-offs, and BMS taps. */

export function renderPackDiagramSVG(spec, side = "top", referenceCellV = 3.7, activePinIndex = null) {
  const layout = computePackLayout(spec, side, referenceCellV);
  const cfg = DIAGRAM_CONFIG;
  const visibleRows = Math.min(layout.parallel, cfg.maxRenderParallel);
  const truncatedRows = layout.parallel > cfg.maxRenderParallel;

  const width = Math.max(420, cfg.marginX * 2 + (layout.series - 1) * cfg.groupPitchX + 40);
  const height = cfg.marginTop + (visibleRows - 1) * cfg.cellPitchY + cfg.marginBottom + (truncatedRows ? 26 : 0);

  const colX = (col) => cfg.marginX + 20 + col * cfg.groupPitchX;
  const rowY = (row) => cfg.marginTop + row * cfg.cellPitchY;
  const stripTopY = rowY(0) - cfg.cellRadius - 4;
  const stripHeight = (visibleRows - 1) * cfg.cellPitchY + cfg.cellRadius * 2 + 8;

  const parts = [];
  parts.push(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}" role="img" aria-label="${layout.series}S${layout.parallel}P ${side.toUpperCase()} side wiring diagram">`
  );

  // Subtle holder outline
  parts.push(
    `<rect x="16" y="28" width="${width - 32}" height="${height - 44}" rx="12" fill="none" stroke="#94a3b8" stroke-dasharray="6 4" stroke-width="1.2"/>`
  );

  // Header label inside SVG
  const sideHeading = side === "top"
    ? `TOP SIDE — ${layout.series}S${layout.parallel}P (${layout.series * layout.parallel} cells)`
    : `BOTTOM SIDE (FLIPPED L↔R) — ${layout.series}S${layout.parallel}P`;
  parts.push(
    `<text x="24" y="18" font-family="Segoe UI, sans-serif" font-size="12" font-weight="700" fill="currentColor">${escapeXML(sideHeading)}</text>`
  );

  // Inter-group fish paper isolation dividers
  for (let col = 0; col < layout.series - 1; col++) {
    const midX = (colX(col) + colX(col + 1)) / 2;
    parts.push(
      `<line x1="${midX}" y1="${stripTopY - 6}" x2="${midX}" y2="${stripTopY + stripHeight + 6}" stroke="${cfg.colors.isoStroke}" stroke-width="2" stroke-dasharray="4 3" opacity="0.75"/>`
    );
  }

  // Parallel nickel strips per group
  for (const g of layout.groups) {
    const x = colX(g.col);
    parts.push(
      `<rect x="${x - 18}" y="${stripTopY}" width="36" height="${stripHeight}" rx="7" fill="${cfg.colors.stripFill}" stroke="${cfg.colors.stripStroke}" stroke-width="1.4"/>`
    );
  }

  // Series bridges on this visible side
  for (const b of layout.bridges) {
    const x1 = Math.min(colX(b.fromCol), colX(b.toCol)) - 18;
    const x2 = Math.max(colX(b.fromCol), colX(b.toCol)) + 18;
    const bridgeW = x2 - x1;
    parts.push(
      `<rect x="${x1}" y="${stripTopY}" width="${bridgeW}" height="${stripHeight}" rx="8" fill="rgba(24, 88, 156, 0.12)" stroke="${cfg.colors.bmsFill}" stroke-width="1.8"/>`
    );

    const midX = (colX(b.fromCol) + colX(b.toCol)) / 2;
    const tapY = stripTopY + stripHeight + 22;
    const isHighlighted = activePinIndex === b.fromGroup;
    const tapFill = isHighlighted ? cfg.colors.bmsActive : cfg.colors.bmsFill;
    parts.push(
      `<line x1="${midX}" y1="${stripTopY + stripHeight}" x2="${midX}" y2="${tapY - 10}" stroke="${tapFill}" stroke-width="2"/>`,
      `<circle cx="${midX}" cy="${tapY}" r="11" fill="${tapFill}" data-pin="${b.fromGroup}"/>`,
      `<text x="${midX}" y="${tapY + 4}" text-anchor="middle" font-family="Consolas, monospace" font-size="10" font-weight="700" fill="#ffffff">${escapeXML(b.tapLabel)}</text>`
    );
  }

  // Individual cells & polarity symbols
  for (const g of layout.groups) {
    const x = colX(g.col);
    const isPos = g.visiblePolarity === "+";
    const fill = isPos ? cfg.colors.posFill : cfg.colors.negFill;

    // Group header
    parts.push(
      `<text x="${x}" y="46" text-anchor="middle" font-family="Consolas, monospace" font-size="11" font-weight="700" fill="currentColor">G${g.groupIndex} (${g.visiblePolarity})</text>`
    );

    for (let r = 0; r < visibleRows; r++) {
      const y = rowY(r);
      if (isPos) {
        // Barley/fish paper positive insulator ring halo
        parts.push(
          `<circle cx="${x}" cy="${y}" r="${cfg.cellRadius + 2.5}" fill="none" stroke="${cfg.colors.posRing}" stroke-width="2"/>`
        );
      }
      parts.push(
        `<circle cx="${x}" cy="${y}" r="${cfg.cellRadius}" fill="${fill}" stroke="#ffffff" stroke-width="1.2"/>`,
        `<text x="${x}" y="${y + 4.5}" text-anchor="middle" font-family="Consolas, monospace" font-size="13" font-weight="700" fill="#ffffff">${g.visiblePolarity}</text>`
      );
    }

    // Main B- and B+ terminal callouts when visible on this face
    if (g.isBMinusSide) {
      const isHighlighted = activePinIndex === 0;
      const badgeColor = isHighlighted ? cfg.colors.bmsActive : "#1f2937";
      const yBadge = stripTopY + stripHeight + 22;
      parts.push(
        `<rect x="${x - 24}" y="${yBadge - 11}" width="48" height="22" rx="5" fill="${badgeColor}"/>`,
        `<text x="${x}" y="${yBadge + 4}" text-anchor="middle" font-family="Consolas, monospace" font-size="10" font-weight="700" fill="#ffffff">B− 0V</text>`
      );
    }
    if (g.isBPlusSide) {
      const isHighlighted = activePinIndex === layout.series;
      const badgeColor = isHighlighted ? cfg.colors.bmsFill : cfg.colors.posFill;
      const yBadge = stripTopY + stripHeight + 22;
      parts.push(
        `<rect x="${x - 28}" y="${yBadge - 11}" width="56" height="22" rx="5" fill="${badgeColor}"/>`,
        `<text x="${x}" y="${yBadge + 4}" text-anchor="middle" font-family="Consolas, monospace" font-size="10" font-weight="700" fill="#ffffff">B+ (B${layout.series})</text>`
      );
    }
  }

  if (truncatedRows) {
    parts.push(
      `<text x="${width / 2}" y="${height - 10}" text-anchor="middle" font-family="Segoe UI, sans-serif" font-size="11" fill="#64748b">Showing first ${visibleRows} of ${layout.parallel} parallel cells per group (all ${layout.parallel} share the same orientation).</text>`
    );
  }

  parts.push("</svg>");
  return { svg: parts.join(""), layout };
}

function escapeXML(s) {
  return String(s)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}
