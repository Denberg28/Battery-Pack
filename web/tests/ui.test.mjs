import test from "node:test";
import assert from "node:assert/strict";

import { computePackLayout, renderPackDiagramSVG } from "../diagram.js";
import { parseCellCSV, generateCellTemplate } from "../app.js";

test("computePackLayout alternates top polarity and flips left-to-right on bottom", () => {
  const top = computePackLayout({ series: 4, parallel: 2 }, "top", 3.7);
  assert.equal(top.groups.length, 4);
  assert.deepEqual(
    top.groups.map((g) => `${g.groupIndex}${g.visiblePolarity}`),
    ["1-", "2+", "3-", "4+"]
  );
  // On 4S top side, only even->odd bridge G2->G3 appears on top
  assert.equal(top.bridges.length, 1);
  assert.equal(top.bridges[0].fromGroup, 2);
  assert.equal(top.bridges[0].toGroup, 3);

  const bottom = computePackLayout({ series: 4, parallel: 2 }, "bottom", 3.7);
  // Flipped left-to-right: columns are G4, G3, G2, G1 with inverted polarity
  assert.deepEqual(
    bottom.groups.map((g) => `${g.groupIndex}${g.visiblePolarity}`),
    ["4-", "3+", "2-", "1+"]
  );
  // On 4S bottom side, odd->even bridges G1->G2 and G3->G4 appear
  assert.equal(bottom.bridges.length, 2);
  assert.deepEqual(
    bottom.bridges.map((b) => `${b.fromGroup}->${b.toGroup}`),
    ["1->2", "3->4"]
  );

  // Total BMS taps = S + 1 (B- plus B1..B4)
  assert.equal(top.taps.length, 5);
  assert.equal(top.taps[0].label, "B-");
  assert.equal(top.taps[4].expectedV, 14.8);
});

test("renderPackDiagramSVG produces valid SVG with Top and Bottom indicators", () => {
  const topRes = renderPackDiagramSVG({ series: 4, parallel: 3 }, "top", 3.7, 2);
  assert.ok(topRes.svg.startsWith("<svg "));
  assert.ok(topRes.svg.includes("TOP SIDE — 4S3P (12 cells)"));
  assert.ok(topRes.svg.includes("B− 0V"));
  assert.ok(topRes.svg.includes("B+ (B4)"));

  const botRes = renderPackDiagramSVG({ series: 4, parallel: 12 }, "bottom", 3.7, 1);
  assert.ok(botRes.svg.includes("BOTTOM SIDE (FLIPPED L↔R)"));
  assert.ok(botRes.svg.includes("Showing first 10 of 12 parallel cells"));
});

test("parseCellCSV handles labeled and unlabeled multimeter logs", () => {
  const csv = `
    # bench log
    C01, 3.702, 2980, 27
    C02, 3.705, 3010, 28
    3.699, 2990
  `;
  const cells = parseCellCSV(csv, 3000);
  assert.equal(cells.length, 3);
  assert.equal(cells[0].id, "C01");
  assert.equal(cells[0].voltageV, 3.702);
  assert.equal(cells[0].capacityMah, 2980);
  assert.equal(cells[2].id, "C03");
  assert.equal(cells[2].voltageV, 3.699);
});

test("generateCellTemplate creates SxP cells with expected defaults", () => {
  const list = generateCellTemplate(4, 2, 3.7, 3000, 28);
  assert.equal(list.length, 8);
  assert.equal(list[0].id, "C01");
  assert.equal(list[7].id, "C08");
  assert.equal(list[0].voltageV, 3.7);
});
