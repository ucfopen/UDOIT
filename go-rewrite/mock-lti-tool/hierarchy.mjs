export function buildCourseHierarchy(nodes, memberships) {
  const entries = (Array.isArray(nodes) ? nodes : [])
    .filter((node) => node && typeof node === "object")
    .map((node, index) => ({ node, index, parent: null, children: [], memberships: [] }));
  const byExternalID = new Map();
  for (const entry of entries) {
    const externalID = entry.node.externalId;
    if (externalID != null && externalID !== "" && !byExternalID.has(String(externalID))) {
      byExternalID.set(String(externalID), entry);
    }
  }

  for (const entry of entries) {
    const parentID = entry.node.parentExternalId;
    const parent = parentID == null || parentID === "" ? null : byExternalID.get(String(parentID));
    if (!parent || parent === entry) {
      continue;
    }
    entry.parent = parent;
  }

  // Break malformed parent cycles so that all nodes remain renderable.
  const visited = new Set();
  const visiting = new Set();
  function visit(entry) {
    if (visited.has(entry)) return;
    if (visiting.has(entry)) {
      return;
    }
    visiting.add(entry);
    if (entry.parent && visiting.has(entry.parent)) {
      entry.parent = null;
    } else if (entry.parent) {
      visit(entry.parent);
    }
    visiting.delete(entry);
    visited.add(entry);
  }
  entries.forEach(visit);

  const roots = entries.filter((entry) => !entry.parent);
  for (const entry of entries) {
    if (entry.parent) entry.parent.children.push(entry);
  }

  const unassignedMemberships = [];
  (Array.isArray(memberships) ? memberships : []).forEach((membership, index) => {
    if (!membership || typeof membership !== "object") return;
    const hierarchyID = membership.hierarchyExternalId;
    const nodeEntry = hierarchyID == null ? null : byExternalID.get(String(hierarchyID));
    if (nodeEntry) nodeEntry.memberships.push({ membership, index });
    else unassignedMemberships.push({ membership, index });
  });

  const sortByPosition = (left, right) => {
    const leftPosition = Number(left.node?.position ?? left.membership?.position);
    const rightPosition = Number(right.node?.position ?? right.membership?.position);
    const leftOrder = Number.isFinite(leftPosition) ? leftPosition : 0;
    const rightOrder = Number.isFinite(rightPosition) ? rightPosition : 0;
    return leftOrder - rightOrder || left.index - right.index;
  };
  function sortTree(entry) {
    entry.children.sort(sortByPosition);
    entry.memberships.sort(sortByPosition);
    entry.memberships = entry.memberships.map(({ membership }) => membership);
    entry.children.forEach(sortTree);
  }
  roots.sort(sortByPosition);
  roots.forEach(sortTree);

  return {
    roots,
    unassignedMemberships: unassignedMemberships
      .sort(sortByPosition)
      .map(({ membership }) => membership),
  };
}
