import { buildCourseHierarchy } from "./hierarchy.mjs";

const defaultsKey = "mock-lti-tool.defaults";

const launchModeEl = document.getElementById("launch-mode");
const launchDetailsEl = document.getElementById("launch-details");
const authStatusEl = document.getElementById("auth-status");
const lastRequestEl = document.getElementById("last-request");
const responseOutputEl = document.getElementById("response-output");

const prefsForm = document.getElementById("prefs-form");
const checkAuthBtn = document.getElementById("check-auth");
const loadDashboardBootstrapBtn = document.getElementById("load-dashboard-bootstrap");
const dashboardBootstrapStatusEl = document.getElementById("dashboard-bootstrap-status");
const refreshLatestReportBtn = document.getElementById("refresh-latest-report");
const latestReportStatusEl = document.getElementById("latest-report-status");
const latestReportSummaryEl = document.getElementById("latest-report-summary");
const scanCourseBtn = document.getElementById("scan-course");
const helloFilesBtn = document.getElementById("hello-files");
const deleteFileBtn = document.getElementById("delete-file");
const saveDefaultsBtn = document.getElementById("save-defaults");
const replayBtn = document.getElementById("replay");
const fileIDInput = document.getElementById("file-id");
const courseIDInput = document.getElementById("course-id-input");
const realtimeStatusEl = document.getElementById("realtime-status");
const scanProgressEl = document.getElementById("scan-progress");
const hierarchyCountEl = document.getElementById("hierarchy-count");
const hierarchyStatusEl = document.getElementById("hierarchy-status");
const hierarchyTreeEl = document.getElementById("hierarchy-tree");
const htmlIssuePanel = document.getElementById("html-issue-panel");
const htmlIssuePosition = document.getElementById("html-issue-position");
const htmlIssueSummary = document.getElementById("html-issue-summary");
const htmlIssueStatus = document.getElementById("html-issue-status");
const htmlEditor = document.getElementById("issue-html-editor");
const previousHtmlIssueBtn = document.getElementById("previous-html-issue");
const nextHtmlIssueBtn = document.getElementById("next-html-issue");
const reloadIssueHtmlBtn = document.getElementById("reload-issue-html");
const saveIssueHtmlBtn = document.getElementById("save-issue-html");

const markIssueBtn = document.getElementById("mark-issue");
const issueIDInput = document.getElementById("issue-id-input");

// consider rename? these are long
const markFileIssueBtn = document.getElementById("mark-file-issue");
const fileIssueIDInput = document.getElementById("file-issue-id-input");
const uploadFileIssueIDInput = document.getElementById("upload-file-issue-id");
const replacementFileInput = document.getElementById("replacement-file");
const replaceFileButton = document.getElementById("begin-file-upload");
const uploadStatusEl = document.getElementById("upload-status");
const revertFileButton = document.getElementById("revert-file");
const revertFileIDInput = document.getElementById("revert-file-id");
const revertStatusEl = document.getElementById("revert-status");

const storedDefaults = loadDefaults();
applyDefaults(storedDefaults);

let lastRequestConfig = null;
let htmlIssues = [];
let selectedHtmlIssueIndex = -1;
let issueHTMLRequestID = 0;
let activeScanCourseID = null;
let launchedCourseID = null;
let uploadState = {
  sessionID: "",
  instruction: null,
  file: null,
};
renderLaunchContext();
connectRealtimeEvents();

checkAuthBtn.addEventListener("click", async () => {
  const userID = Number(prefsForm.elements.userId.value || 0);
  if (!userID) {
    renderError("Set a user ID first so the auth check can call /users/:id/preferences.");
    return;
  }

  await runRequest({
    label: "Auth/session probe",
    method: "PATCH",
    path: `/go/users/me/preferences`,
    body: {
      theme: prefsForm.elements.theme.value,
      textSpacing: Number(prefsForm.elements.textSpacing.value || 100),
      lang: prefsForm.elements.lang.value || "en",
    },
    onComplete: (res) => {
      if (res.ok) {
        authStatusEl.textContent = "Authenticated";
        authStatusEl.classList.remove("error");
      } else {
        authStatusEl.textContent = `Not authenticated (${res.status})`;
        authStatusEl.classList.add("error");
      }
    },
  });
});

loadDashboardBootstrapBtn.addEventListener("click", async () => {
  await runRequest({
    label: "Dashboard bootstrap",
    method: "GET",
    path: "/go/api/dashboard/bootstrap",
    onComplete: async (response, payload) => {
      if (!response.ok) {
        dashboardBootstrapStatusEl.textContent = `Bootstrap failed (${response.status})`;
        dashboardBootstrapStatusEl.classList.add("error");
        return;
      }
      dashboardBootstrapStatusEl.textContent = "Bootstrap loaded";
      dashboardBootstrapStatusEl.classList.remove("error");
      if (payload.course?.id) {
        launchedCourseID = Number(payload.course.id);
        courseIDInput.value = String(launchedCourseID);
          await loadReportHistory(launchedCourseID);
      }
      if (payload.user?.id) prefsForm.elements.userId.value = String(payload.user.id);
    },
  });
});

refreshLatestReportBtn.addEventListener("click", async () => {
  const courseID = launchedCourseID || Number(courseIDInput.value || 0);
  if (!courseID) {
    setLatestReportStatus("Load dashboard bootstrap or enter a course ID first.", true);
    return;
  }
  await loadReportHistory(courseID);
});

prefsForm.addEventListener("submit", async (event) => {
  event.preventDefault();

  const userID = Number(prefsForm.elements.userId.value || 0);
  if (!userID) {
    renderError("User ID is required.");
    return;
  }

  await runRequest({
    label: "Update preferences",
    method: "PATCH",
    path: `/go/users/${userID}/preferences`,
    body: {
      theme: prefsForm.elements.theme.value,
      textSpacing: Number(prefsForm.elements.textSpacing.value || 100),
      lang: prefsForm.elements.lang.value || "en",
    },
  });
});

helloFilesBtn.addEventListener("click", async () => {
  await runRequest({
    label: "Files hello",
    method: "GET",
    path: "/go/files/hello",
  });
});

deleteFileBtn.addEventListener("click", async () => {
  const fileID = Number(fileIDInput.value || 0);
  if (!fileID) {
    renderError("Enter a valid file ID.");
    return;
  }

  await runRequest({
    label: "Delete file",
    method: "DELETE",
    path: `/go/files/${fileID}`,
  });
});
scanCourseBtn.addEventListener("click", async () => {
  const courseID = Number(courseIDInput.value || 1);
  activeScanCourseID = courseID;
  issueHTMLRequestID++;
  htmlIssues = [];
  selectedHtmlIssueIndex = -1;
  htmlEditor.value = "";
  htmlIssuePanel.hidden = false;
  renderCourseHierarchy([], []);
  hierarchyCountEl.textContent = "Scanning";
  hierarchyStatusEl.textContent = "Loading course hierarchy…";
  renderHTMLIssueSelection();
  setIssuePanelStatus("Scanning course...");
  scanProgressEl.textContent = "Waiting for scan progress…";
  try {
    const response = await requestJSON(`/go/accessibility/scan/courses/${courseID}`, { method: "POST" });
    renderPayload(response.payload);
    if (!response.ok) throw new Error(response.payload?.error?.message || `Scan failed (${response.status})`);
    renderCourseHierarchy(response.payload?.hierarchyNodes, response.payload?.resourceMemberships);
    scanProgressEl.textContent = "Scan complete.";
    htmlIssues = Array.isArray(response.payload?.issues) ? response.payload.issues : [];
    htmlIssuePanel.hidden = false;
    if (htmlIssues.length === 0) {
      selectedHtmlIssueIndex = -1;
      renderHTMLIssueSelection();
      setIssuePanelStatus("Scan complete. No HTML issues found.");
      await loadReportHistory(courseID);
      return;
    }
    selectedHtmlIssueIndex = 0;
    renderHTMLIssueSelection();
    await loadSelectedIssueHTML();
    await loadReportHistory(courseID);
  } catch (error) {
    scanProgressEl.textContent = "Scan failed.";
    hierarchyCountEl.textContent = "Unavailable";
    hierarchyStatusEl.textContent = "The hierarchy could not be loaded for this scan.";
    setIssuePanelStatus(error instanceof Error ? error.message : String(error), true);
  }
});

function renderCourseHierarchy(nodes, memberships) {
  const hierarchy = buildCourseHierarchy(nodes, memberships);
  const nodeCount = hierarchy.roots.reduce((count, entry) => count + countHierarchyNodes(entry), 0);
  const membershipCount = hierarchy.roots.reduce((count, entry) => count + countHierarchyMemberships(entry), 0)
    + hierarchy.unassignedMemberships.length;

  hierarchyTreeEl.replaceChildren();
  hierarchyCountEl.textContent = `${nodeCount} node${nodeCount === 1 ? "" : "s"} · ${membershipCount} placement${membershipCount === 1 ? "" : "s"}`;

  if (nodeCount === 0 && membershipCount === 0) {
    hierarchyStatusEl.textContent = "No hierarchy nodes or resource placements were returned for this course.";
    return;
  }

  hierarchyStatusEl.textContent = "Course structure and resource placements from the latest scan.";
  if (hierarchy.roots.length > 0) {
    const list = document.createElement("ul");
    list.className = "hierarchy-list";
    hierarchy.roots.forEach((entry) => list.appendChild(renderHierarchyNode(entry)));
    hierarchyTreeEl.appendChild(list);
  }

  if (hierarchy.unassignedMemberships.length > 0) {
    const section = document.createElement("section");
    section.className = "hierarchy-unassigned";
    const heading = document.createElement("h3");
    heading.textContent = "Placements without a hierarchy node";
    section.appendChild(heading);
    section.appendChild(renderMembershipList(hierarchy.unassignedMemberships));
    hierarchyTreeEl.appendChild(section);
  }
}

function renderHierarchyNode(entry) {
  const item = document.createElement("li");
  item.className = "hierarchy-node";

  const heading = document.createElement("div");
  heading.className = "hierarchy-node-heading";
  const title = document.createElement("span");
  title.className = "hierarchy-node-title";
  title.textContent = entry.node.title || entry.node.externalId || "Untitled node";
  const kind = document.createElement("span");
  kind.className = "hierarchy-kind";
  kind.textContent = entry.node.kind || "node";
  heading.append(title, kind);
  item.appendChild(heading);

  const meta = document.createElement("p");
  meta.className = "hierarchy-meta";
  meta.textContent = `Position ${displayValue(entry.node.position)} · ${entry.node.externalId || "No external ID"}`;
  item.appendChild(meta);

  if (entry.memberships.length > 0) {
    item.appendChild(renderMembershipList(entry.memberships));
  } else {
    const empty = document.createElement("p");
    empty.className = "placement-empty";
    empty.textContent = "No resource placements.";
    item.appendChild(empty);
  }

  if (entry.children.length > 0) {
    const children = document.createElement("ul");
    children.className = "hierarchy-list";
    entry.children.forEach((child) => children.appendChild(renderHierarchyNode(child)));
    item.appendChild(children);
  }
  return item;
}

function renderMembershipList(memberships) {
  const list = document.createElement("ul");
  list.className = "placement-list";
  memberships.forEach((membership) => {
    const item = document.createElement("li");
    item.className = "placement";

    const heading = document.createElement("div");
    heading.className = "placement-heading";
    const title = document.createElement("span");
    title.className = "placement-title";
    title.textContent = membership.externalData?.title || `${membership.resourceKind || "resource"} ${displayValue(membership.resourceId)}`;
    const kind = document.createElement("span");
    kind.className = "placement-kind";
    kind.textContent = membership.resourceKind || "resource";
    heading.append(title, kind);
    item.appendChild(heading);

    const meta = document.createElement("p");
    meta.className = "placement-meta";
    meta.textContent = `Resource ID ${displayValue(membership.resourceId)} · ${membership.resourceExternalId || "No external resource ID"} · Position ${displayValue(membership.position)} · Placement ${membership.externalId || "No external ID"}`;
    item.appendChild(meta);
    list.appendChild(item);
  });
  return list;
}

function countHierarchyNodes(entry) {
  return 1 + entry.children.reduce((count, child) => count + countHierarchyNodes(child), 0);
}

function countHierarchyMemberships(entry) {
  return entry.memberships.length + entry.children.reduce((count, child) => count + countHierarchyMemberships(child), 0);
}

function displayValue(value) {
  return value == null || value === "" ? "—" : String(value);
}

function connectRealtimeEvents() {
  const events = new EventSource("/go/events", { withCredentials: true });
  events.onopen = () => {
    realtimeStatusEl.textContent = "Events connected";
    realtimeStatusEl.classList.remove("error");
  };
  events.onerror = () => {
    realtimeStatusEl.textContent = "Reconnecting to events…";
    realtimeStatusEl.classList.add("error");
  };
  events.addEventListener("scan.progress", (event) => {
    try {
      const progress = JSON.parse(event.data);
      if (Number(progress.courseId) !== activeScanCourseID) return;
      const labels = {
        starting: "Starting course scan…",
        synchronizing: "Synchronizing course content…",
        scanning: "Checking content for accessibility issues…",
        saving: "Saving scan results…",
        complete: "Scan complete.",
        failed: "Scan failed.",
      };
      scanProgressEl.textContent = labels[progress.stage] || `Scan: ${progress.stage}`;
    } catch (error) {
      console.error("Invalid scan progress event", error);
    }
  });
}

async function loadReportHistory(courseID) {
  setLatestReportStatus("Loading report history...");
  refreshLatestReportBtn.disabled = true;
  latestReportSummaryEl.replaceChildren();
  try {
    const response = await requestJSON(`/go/accessibility/courses/${courseID}/reports`);
    if (!response.ok) {
      const message = response.payload?.error?.message;
      throw new Error(message || `Report request failed (${response.status})`);
    }
    const reports = response.payload?.reports || [];
    if (reports.length === 0) {
      setLatestReportStatus("No scan history found for this course.");
      return;
    }
    for (const report of reports) {
      const heading = document.createElement("h3");
      heading.textContent = `Scan ${report.courseScanId} · ${report.createdAt}`;
      latestReportSummaryEl.appendChild(heading);
      const details = document.createElement("dl");
      details.className = "details";
      for (const [label, value] of [
        ["Errors", report.errorCount],
        ["Suggestions", report.suggestionCount],
        ["Files", report.filesTotal],
        ["Files reviewed", report.filesReviewed],
        ["Files pending review", report.filesPendingReview],
        ["Items scanned", report.itemsScanned],
        ["Fixed", report.contentFixed],
        ["Resolved", report.contentResolved],
      ]) addReportDetail(details, label, value);
      latestReportSummaryEl.appendChild(details);
    }
    setLatestReportStatus(`${reports.length} scan report(s) loaded.`);
  } catch (error) {
    setLatestReportStatus(error instanceof Error ? error.message : String(error), true);
  } finally {
    refreshLatestReportBtn.disabled = false;
  }
}

function addReportDetail(list, label, value) {
  const term = document.createElement("dt");
  term.textContent = label;
  const description = document.createElement("dd");
  description.textContent = value == null || value === "" ? "—" : String(value);
  list.append(term, description);
}

function setLatestReportStatus(message, isError = false) {
  latestReportStatusEl.textContent = message;
  latestReportStatusEl.classList.toggle("error", isError);
}

previousHtmlIssueBtn.addEventListener("click", async () => {
  if (selectedHtmlIssueIndex <= 0) return;
  selectedHtmlIssueIndex--;
  htmlEditor.value = "";
  renderHTMLIssueSelection();
  await loadSelectedIssueHTML();
});

nextHtmlIssueBtn.addEventListener("click", async () => {
  if (selectedHtmlIssueIndex >= htmlIssues.length - 1) return;
  selectedHtmlIssueIndex++;
  htmlEditor.value = "";
  renderHTMLIssueSelection();
  await loadSelectedIssueHTML();
});

reloadIssueHtmlBtn.addEventListener("click", loadSelectedIssueHTML);

saveIssueHtmlBtn.addEventListener("click", async () => {
  const issue = selectedHTMLIssue();
  if (!issue) return;
  setIssuePanelStatus("Saving HTML...");
  try {
    const response = await requestJSON(`/go/accessibility/issues/${issue.id}/html`, {
      method: "POST",
      body: { html: htmlEditor.value },
    });
    renderPayload(response.payload);
    if (!response.ok) throw new Error(response.payload?.error?.message || `Save failed (${response.status})`);
    issue.status = "marked_as_reviewed";
    issue.fixedAt = new Date().toISOString();
    setIssuePanelStatus("HTML saved and issue marked as reviewed.");
    renderHTMLIssueSelection();
  } catch (error) {
    setIssuePanelStatus(error instanceof Error ? error.message : String(error), true);
  }
});

markIssueBtn.addEventListener("click", async () => {
  if (!issueIDInput.value) console.log("Put a number");

  console.log("Marking issue");

  await runRequest({
    label: "Marked Issue as Reviewed",
    method: "PATCH",
    path: `/go/accessibility/mark-reviewed/issues/${issueIDInput.value}`,
  });

  console.log("Marked issue as reviewed");
});

markFileIssueBtn.addEventListener("click", async () => {
  console.log("Marking file issue");

  await runRequest({
    label: "Marked File issue as reviewed",
    method: "PATCH",
    path: `/go/accessibility/mark-file-reviewed/issues/${fileIssueIDInput.value}`
  });
  
  console.log("marked issue as reviewed")
});

replaceFileButton.addEventListener("click", async () => {
  const fileIssueID = Number(uploadFileIssueIDInput.value || 0);
  const file = replacementFileInput.files?.[0];
  if (!fileIssueID || !file) {
    uploadStatusEl.textContent = "Choose an issue and file first";
    uploadStatusEl.classList.add("error");
    return;
  }

  uploadStatusEl.textContent = "Negotiating upload...";
  uploadStatusEl.classList.remove("error");
  try {
    const response = await fetch(`/go/accessibility/file-issues/${fileIssueID}/upload`, {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ fileName: file.name, fileSize: file.size }),
    });
    const payload = await readJSON(response);
    if (!response.ok) throw new Error(payload?.error?.message || `Begin upload failed (${response.status})`);
    console.log(payload)

    uploadState = {
      sessionID: payload.uploadSessionId,
      instruction: payload,
      file,
    };
    
    uploadStatusEl.textContent = "Uploading to target";

    const formData = new FormData();
    for (let [key, value] of Object.entries(payload.fields || {})) {
      formData.append(key, value);
    }

    formData.append("file", file);

    const uploadTargetResponse = await fetch(payload.url, {
      method: payload.method || "POST",
      headers: payload.headers || {},
      body: formData,
    })

    if (!uploadTargetResponse.ok) throw new Error(`Upload to target failed (${uploadTargetResponse.status})`);
    const uploadResponse = await readUploadResponse(uploadTargetResponse);


    uploadStatusEl.textContent = "Upload to target complete, finalizing replacement...";
    const completeResponse = await fetch(`/go/accessibility/file-issues/${fileIssueID}/upload/complete`, {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        uploadSessionId: uploadState.sessionID,
        uploadResponse,
      }),
    });

    const completePayload = await readJSON(completeResponse);
    if (!completeResponse.ok) throw new Error(completePayload?.error?.message || `Complete upload failed (${completeResponse.status})`);

    uploadStatusEl.textContent = "Replacement complete";

    renderPayload(completePayload);
  } catch (error) {
    uploadStatusEl.textContent = error instanceof Error ? error.message : String(error);
    uploadStatusEl.classList.add("error");
  }
});

revertFileButton.addEventListener("click", async () => {
  const fileID = Number(revertFileIDInput.value || 0);
  if (!fileID) {
    revertStatusEl.textContent = "Enter a valid file issue ID";
    revertStatusEl.classList.add("error");
    return;
  }

  revertStatusEl.textContent = "Reverting file references...";
  revertStatusEl.classList.remove("error");
  try {
    const response = await requestJSON(`/go/accessibility/file-issues/${fileID}/revert`, { method: "POST" });
    renderPayload(response.payload);
    if (!response.ok) {
      throw new Error(response.payload?.error?.message || `Revert failed (${response.status})`);
    }
    revertStatusEl.textContent = "Replacement reverted; original file issue reopened";
    const courseID = launchedCourseID || Number(courseIDInput.value || 0);
    if (courseID) await loadReportHistory(courseID);
  } catch (error) {
    revertStatusEl.textContent = error instanceof Error ? error.message : String(error);
    revertStatusEl.classList.add("error");
  }
});

saveDefaultsBtn.addEventListener("click", () => {
  const defaults = {
    userId: Number(prefsForm.elements.userId.value || 0),
    theme: prefsForm.elements.theme.value,
    lang: prefsForm.elements.lang.value || "en",
    textSpacing: Number(prefsForm.elements.textSpacing.value || 100),
    fileId: Number(fileIDInput.value || 1),
  };

  window.localStorage.setItem(defaultsKey, JSON.stringify(defaults));
  renderNotice("Saved defaults locally for this browser.");
});

replayBtn.addEventListener("click", async () => {
  if (!lastRequestConfig) {
    renderError("No previous request available to replay.");
    return;
  }

  await runRequest(lastRequestConfig);
});

function renderLaunchContext() {
  const details = extractLaunchDetails();
  const hasLaunchSignal = Boolean(details.hasState || details.hasIDToken || details.hasLTIHint);

  launchModeEl.textContent = hasLaunchSignal ? "LTI launch context" : "Direct/open";

  launchDetailsEl.replaceChildren();

  addDetail("Page URL", window.location.href);
  addDetail("Method", details.method);
  addDetail("Has state", String(details.hasState));
  addDetail("Has id_token", String(details.hasIDToken));
  addDetail("LTI params seen", String(details.hasLTIHint));
  if (details.iss) addDetail("Issuer", details.iss);
  if (details.loginHint) addDetail("Login hint", details.loginHint);
  if (details.clientID) addDetail("Client ID", details.clientID);
  if (details.targetLinkURI) addDetail("Target link URI", details.targetLinkURI);
}

function extractLaunchDetails() {
  const query = new URLSearchParams(window.location.search);
  const hashQuery = new URLSearchParams(window.location.hash.replace(/^#/, ""));

  const anyLookup = (key) => query.get(key) || hashQuery.get(key) || "";

  const iss = anyLookup("iss");
  const loginHint = anyLookup("login_hint");
  const clientID = anyLookup("client_id");
  const targetLinkURI = anyLookup("target_link_uri");
  const state = anyLookup("state");
  const idToken = anyLookup("id_token");

  return {
    method: "GET",
    iss,
    loginHint,
    clientID,
    targetLinkURI,
    hasState: state !== "",
    hasIDToken: idToken !== "",
    hasLTIHint: [iss, loginHint, clientID, targetLinkURI].some((value) => value !== ""),
  };
}

async function runRequest(config) {
  const { label, method, path, body, onComplete } = config;
  const startedAt = performance.now();

  lastRequestConfig = config;
  lastRequestEl.textContent = `${label}: ${method} ${path}`;

  const init = {
    method,
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
    },
  };

  if (body !== undefined) {
    init.body = JSON.stringify(body);
  }

  try {
    const response = await fetch(path, init);
    const elapsedMS = Math.round(performance.now() - startedAt);
    const text = await response.text();
    const pretty = tryPrettyJSON(text);
    let payload;
    try {
      payload = JSON.parse(text);
    } catch {
      payload = null;
    }

    responseOutputEl.textContent = [
      `${response.status} ${response.statusText}`,
      `time=${elapsedMS}ms`,
      "",
      pretty,
    ].join("\n");

    if (typeof onComplete === "function") {
      onComplete(response, payload);
    }
  } catch (error) {
    renderError(`Request failed: ${error instanceof Error ? error.message : String(error)}`);
  }
}

function selectedHTMLIssue() {
  if (selectedHtmlIssueIndex < 0 || selectedHtmlIssueIndex >= htmlIssues.length) return null;
  return htmlIssues[selectedHtmlIssueIndex];
}

function renderHTMLIssueSelection() {
  const issue = selectedHTMLIssue();
  const count = htmlIssues.length;
  htmlIssuePosition.textContent = count ? `${selectedHtmlIssueIndex + 1} of ${count}` : "0 of 0";
  previousHtmlIssueBtn.disabled = selectedHtmlIssueIndex <= 0;
  nextHtmlIssueBtn.disabled = selectedHtmlIssueIndex < 0 || selectedHtmlIssueIndex >= count - 1;
  reloadIssueHtmlBtn.disabled = !issue;
  saveIssueHtmlBtn.disabled = !issue;
  if (!issue) {
    htmlIssueSummary.textContent = count ? "No issue selected." : "No HTML issues found in the last scan.";
    htmlEditor.value = "";
    return;
  }
  const status = issue.status || "unknown status";
  htmlIssueSummary.textContent = `Issue ${issue.id} · ${issue.scanRuleId} · ${issue.severity} · ${status} · content item ${issue.contentItemId} · ${issue.contentXPath}`;
}

async function loadSelectedIssueHTML() {
  const issue = selectedHTMLIssue();
  if (!issue) return;
  const requestID = ++issueHTMLRequestID;
  setIssuePanelStatus("Loading current HTML...");
  reloadIssueHtmlBtn.disabled = true;
  try {
    const response = await requestJSON(`/go/accessibility/issues/${issue.id}/html`, { method: "GET" });
    if (requestID !== issueHTMLRequestID) return;
    renderPayload(response.payload);
    if (!response.ok) throw new Error(response.payload?.error?.message || `Load failed (${response.status})`);
    htmlEditor.value = typeof response.payload?.html === "string" ? response.payload.html : "";
    setIssuePanelStatus("Current HTML loaded. Edit it and save when ready.");
  } catch (error) {
    if (requestID === issueHTMLRequestID) {
      setIssuePanelStatus(error instanceof Error ? error.message : String(error), true);
    }
  } finally {
    if (requestID === issueHTMLRequestID) reloadIssueHtmlBtn.disabled = !selectedHTMLIssue();
  }
}

function setIssuePanelStatus(message, isError = false) {
  htmlIssueStatus.textContent = message;
  htmlIssueStatus.classList.toggle("error", isError);
}

async function requestJSON(path, { method = "GET", body } = {}) {
  const init = {
    method,
    credentials: "include",
    headers: { "Content-Type": "application/json" },
  };
  if (body !== undefined) init.body = JSON.stringify(body);
  const response = await fetch(path, init);
  return { ok: response.ok, status: response.status, payload: await readJSON(response) };
}

function addDetail(label, value) {
  const dt = document.createElement("dt");
  dt.textContent = label;
  const dd = document.createElement("dd");
  dd.textContent = value;
  launchDetailsEl.appendChild(dt);
  launchDetailsEl.appendChild(dd);
}

function applyDefaults(defaults) {
  if (!defaults) {
    return;
  }

  if (defaults.userId) prefsForm.elements.userId.value = String(defaults.userId);
  if (defaults.theme) prefsForm.elements.theme.value = defaults.theme;
  if (defaults.lang) prefsForm.elements.lang.value = defaults.lang;
  if (defaults.textSpacing) prefsForm.elements.textSpacing.value = String(defaults.textSpacing);
  if (defaults.fileId) fileIDInput.value = String(defaults.fileId);
}

function loadDefaults() {
  try {
    const raw = window.localStorage.getItem(defaultsKey);
    if (!raw) {
      return null;
    }
    return JSON.parse(raw);
  } catch {
    return null;
  }
}

function tryPrettyJSON(raw) {
  try {
    const parsed = JSON.parse(raw);
    return JSON.stringify(parsed, null, 2);
  } catch {
    return raw || "<empty body>";
  }
}

function renderError(message) {
  responseOutputEl.textContent = `Error\n\n${message}`;
}

function renderNotice(message) {
  responseOutputEl.textContent = `Notice\n\n${message}`;
}

async function readJSON(response) {
  const text = await response.text();
  try {
    return JSON.parse(text);
  } catch {
    return { raw: text };
  }
}

async function readUploadResponse(response) {
  const text = await response.text();
  try {
    return JSON.parse(text);
  } catch {
    return { raw: text, status: response.status };
  }
}

function renderPayload(payload) {
  responseOutputEl.textContent = JSON.stringify(payload, null, 2);
}
