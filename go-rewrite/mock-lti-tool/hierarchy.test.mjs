import assert from "node:assert/strict";
import test from "node:test";
import { buildCourseHierarchy } from "./hierarchy.mjs";

test("builds an empty hierarchy from empty or missing scan data", () => {
  assert.deepEqual(buildCourseHierarchy([], []), { roots: [], unassignedMemberships: [] });
  assert.deepEqual(buildCourseHierarchy(null, null), { roots: [], unassignedMemberships: [] });
});

test("nests and orders hierarchy nodes while retaining repeated placements", () => {
  const filePlacementA = { externalId: "placement:a", hierarchyExternalId: "module:1", resourceKind: "file", resourceExternalId: "file:7", resourceId: 7, position: 2 };
  const pagePlacement = { externalId: "placement:page", hierarchyExternalId: "module:1", resourceKind: "content", resourceExternalId: "page:4", resourceId: 4, position: 1 };
  const filePlacementB = { externalId: "placement:b", hierarchyExternalId: "module:1", resourceKind: "file", resourceExternalId: "file:7", resourceId: 7, position: 3 };
  const result = buildCourseHierarchy(
    [
      { externalId: "module:child", parentExternalId: "module:1", kind: "module", title: "Nested", position: 2 },
      { externalId: "module:1", kind: "module", title: "Root", position: 1 },
    ],
    [filePlacementA, pagePlacement, filePlacementB],
  );

  assert.equal(result.roots.length, 1);
  assert.equal(result.roots[0].node.externalId, "module:1");
  assert.deepEqual(result.roots[0].memberships, [pagePlacement, filePlacementA, filePlacementB]);
  assert.equal(result.roots[0].children[0].node.externalId, "module:child");
  assert.equal(result.roots[0].memberships.filter((placement) => placement.resourceId === 7).length, 2);
});

test("keeps memberships without a known hierarchy node visible", () => {
  const orphan = { externalId: "placement:orphan", hierarchyExternalId: "missing", resourceKind: "file", resourceId: 9 };
  const result = buildCourseHierarchy([], [orphan]);

  assert.deepEqual(result.roots, []);
  assert.deepEqual(result.unassignedMemberships, [orphan]);
});

test("breaks malformed parent cycles without losing nodes", () => {
  const result = buildCourseHierarchy([
    { externalId: "a", parentExternalId: "b", position: 1 },
    { externalId: "b", parentExternalId: "a", position: 2 },
  ], []);

  assert.equal(result.roots.length, 1);
  assert.equal(result.roots[0].node.externalId, "b");
  assert.equal(result.roots[0].children[0].node.externalId, "a");
});
