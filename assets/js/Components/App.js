import React, { useState, useCallback, useEffect, useRef } from "react";

import "../../css/udoit4-theme.css";
import Header from "./Header";
import WelcomePage from "./WelcomePage";
import HomePage from "./HomePage";
import FixIssuesPage from "./FixIssuesPage";
import ReviewFilesPage from "./ReviewFilesPage";
import ReportsPage from "./ReportsPage";
import SettingsPage from "./SettingsPage";
import MessageTray from "./Widgets/MessageTray";
import { analyzeReport } from "../Services/Report";
import { DEFAULT_USER_SETTINGS, ISSUE_STATE } from "../Services/Constants";
import { api } from "../Services/Api";

async function shouldFollowScan(readStatus, hasObservedActiveScan) {
  try {
    const status = await readStatus();
    return status?.active === true || hasObservedActiveScan();
  } catch {
    // The scan endpoint still performs the authoritative lock check.
    return hasObservedActiveScan();
  }
}

export default function App(initialData) {
  const [nextMessage, setNextMessage] = useState("");
  const [untranslatedMessage, setUntranslatedMessage] = useState("");
  const [report, setReport] = useState(initialData.report || null);
  const [labels, setLabels] = useState(initialData.labels ?? []);
  const [instanceInfo, setInstanceInfo] = useState(initialData.instanceInfo);
  const [preferences, setPreferences] = useState(initialData.preferences);
  const [textSpacing, setTextSpacing] = useState(preferences.textSpacing);
  const [sections, setSections] = useState([]);

  const [navigation, setNavigation] = useState("summary");
  const [syncComplete, setSyncComplete] = useState(false);
  const [scanState, setScanState] = useState("loading");
  const [scanProgress, setScanProgress] = useState(null);
  const activeScanObserved = useRef(false);
  const [hasNewReport, setHasNewReport] = useState(false);
  const [initialSeverity, setInitialSeverity] = useState("");
  const [initialSearchTerm, setInitialSearchTerm] = useState("");
  const [contentItemCache, setContentItemCache] = useState([]);
  const [sessionIssues, setSessionIssues] = useState({});
  const [sessionFiles, setSessionFiles] = useState({});
  const [welcomeClosed, setWelcomeClosed] = useState(false);
  const [modalActive, setModalActive] = useState(false);

  // `t` is used for text/translation. It will return the translated string if it exists
  // in the settings.labels object.
  const t = useCallback(
    (key, values = {}) => {
      let translatedText =
        labels[key] && labels[key] !== "" ? labels[key] : key;
      if (values && Object.keys(values).length > 0) {
        Object.keys(values).forEach((key) => {
          translatedText = translatedText.replace(`{${key}}`, values[key]);
        });
      }
      return translatedText;
    },
    [labels],
  );

  const scanCourse = useCallback(() => {
    return api.scanCourse(instanceInfo.course.id);
  }, [instanceInfo]);

  const fullRescan = useCallback(() => {
    return api.fullRescan(instanceInfo.course.id);
  }, [instanceInfo]);

  // When user settings are updated and the language changes, we need to send alerts, but also wait a tick for the settings to update.
  // Using the setUntranslatedMessage function will wait for the next render cycle to update the message, with the new language settings.
  useEffect(() => {
    let message = t(untranslatedMessage?.message || "");
    let severity = untranslatedMessage?.severity || "info";
    let visible = untranslatedMessage?.visible || false;

    if (message === "") {
      return;
    }

    if (visible) {
      addMessage({ message: message, severity: severity, visible: true });
    } else if (severity === "error" || severity === "alert") {
      console.error(message);
    } else {
      console.log(message);
    }
  }, [untranslatedMessage]);

  const updateUserPreferences = useCallback((newUserPreferences) => {
    const oldPreferences = structuredClone(preferences);
    setPreferences((old) => ({ ...old, ...newUserPreferences }));

    api
      .updatePreferences(newUserPreferences)
      .then((response) => response.json())
      .then((data) => {
        if (data.user) {
          instanceInfo.user = data.user;
          if (data?.labels) {
            setLabels(data.labels);
          }
          // setUntranslatedMessage({ message: 'msg.settings.updated', severity: 'success', visible: true })
        } else {
          setPreferences(oldPreferences);
          setUntranslatedMessage({
            message: "msg.settings.update_failed",
            severity: "error",
            visible: true,
          });
        }
      });
  }, [instanceInfo]);

  // Session Issues are used to track progress when multiple things are going on at once,
  // and can allow the activeIssue to change without losing information about the previous issue.
  // Each issue has an id and state: { id: issueId, state: 2 }
  // The valid states are set and read in the FixIssuesPage component.
  const updateSessionIssue = (
    issueId,
    issueState = null,
    contentItemId = null,
  ) => {
    if (issueState === null || issueState === ISSUE_STATE.UNCHANGED) {
      let newSessionIssues = Object.assign({}, sessionIssues);
      if (newSessionIssues[issueId]) {
        delete newSessionIssues[issueId];
      }
      setSessionIssues(newSessionIssues);

      if (contentItemId) {
        removeContentItemFromCache(contentItemId);
      }

      return;
    }
    let newSessionIssues = Object.assign({}, sessionIssues, {
      [issueId]: issueState,
    });
    setSessionIssues(newSessionIssues);
  };

  const updateSessionFiles = (
    fileId,
    fileState = null,
    contentItemId = null,
  ) => {
    if (fileState === null || fileState === ISSUE_STATE.UNCHANGED) {
      let newSessionFiles = Object.assign({}, sessionFiles);
      if (newSessionFiles[fileId]) {
        delete newSessionFiles[fileId];
      }
      setSessionFiles(newSessionFiles);

      if (contentItemId) {
        removeContentItemFromCache(contentItemId);
      }

      return;
    }
    let newSessionFiles = Object.assign({}, sessionFiles, {
      [fileId]: fileState,
    });
    setSessionFiles(newSessionFiles);
  };

  const processNewReport = useCallback((rawReport) => {
    const tempReport = analyzeReport(rawReport, ISSUE_STATE);
    setReport(tempReport);

    api
      .setReportData(tempReport.id, {
        issues: tempReport.issues,
        issuesFixed: tempReport.issuesFixed,
        issuesReviewed: tempReport.issuesReviewed,
        potentialIssues: tempReport.potentialIssues,
        potentialIssuesFixed: tempReport.potentialIssuesFixed,
        potentialIssuesReviewed: tempReport.potentialIssuesReviewed,
        unreviewedFiles: tempReport.unreviewedFiles,
        reviewedFiles: tempReport.reviewedFiles,
        ignoredIssues: tempReport.ignoredIssues.map((issue) => issue.id),
        highestScanRule: tempReport.highestScanRule,
      })
      .then((response) => response.json())
      .then((data) => {
        if (data.errors && data.errors.length > 0) {
          data.errors.forEach((error) => {
            addMessage({ message: error, severity: "error", visible: true });
          });
        }
      })
      .catch((error) => {
        addMessage({
          message: t("msg.sync.error.api"),
          severity: "error",
          visible: true,
        });
      });

    if (tempReport.contentSections) {
      setSections(tempReport.contentSections);
    } else {
      setSections([]);
    }

    if (tempReport.sessionIssues) {
      setSessionIssues(tempReport.sessionIssues);
    }

    if (tempReport.sessionFiles) {
      setSessionFiles(tempReport.sessionFiles);
    }

    let tempContentItems = {};
    for (const key in tempReport.contentItems) {
      tempContentItems[key] = tempReport.contentItems[key];
    }

    setContentItemCache(tempContentItems);
    return tempReport;
  }, [analyzeReport, instanceInfo]);

  const handleNewReport = (data) => {
    if (data.messages) {
      data.messages.forEach((msg) => {
        if (msg.visible) {
          addMessage(msg);
        }
      });
    }
    if (data.errors?.length || !data.data?.id) {
      throw new Error("Scan did not return a report");
    }
    processNewReport(data.data);
    setSyncComplete(true);
    setHasNewReport(true);
    setScanState("success");
  };

  const handleNavigation = (newNavigation) => {
    if (newNavigation === navigation || !syncComplete) {
      return;
    }
    if (newNavigation !== "fixIssues") {
      setInitialSeverity("");
      setInitialSearchTerm("");
    }
    setNavigation(newNavigation);
  };

  const addMessage = (msg) => {
    setNextMessage(msg);
  };

  const processServerError = (response) => {
    let status = response.status || 500;
    let errorMessage = "";
    switch (status) {
      case 400:
        errorMessage = t("msg.sync.error.api");
        break;
      case 401:
        errorMessage = t("msg.sync.error.unauthorized");
        break;
      case 403:
        errorMessage = t("msg.sync.error.forbidden");
        break;
      case 404:
        errorMessage = t("msg.sync.error.not_found");
        break;
      case 413:
        errorMessage = t("msg.file.replace.file_size");
        break;
      case 500:
        errorMessage = "Internal Server Error: Please try again later.";
        break;
      default:
        errorMessage = t("msg.sync.error.connection");
    }
    addMessage({ message: errorMessage, severity: "error", visible: true });
    console.error(`Error: ${errorMessage} (Status: ${status})`);
  };

  const quickIssues = (severity) => {
    if (severity === "FILE") {
      setNavigation("reviewFiles");
      return;
    }
    setInitialSeverity(severity);
    setNavigation("fixIssues");
  };

  const quickSearchTerm = (searchTerm) => {
    setInitialSearchTerm(searchTerm);
    setNavigation("fixIssues");
  };

  const addContentItemToCache = (newContentItem) => {
    let newContentItemCache = Object.assign({}, contentItemCache);
    newContentItemCache[newContentItem.id] = newContentItem;
    setContentItemCache(newContentItemCache);
  };

  const removeContentItemFromCache = (contentItemId) => {
    if (!contentItemId) {
      return;
    }

    let newContentItemCache = Object.assign({}, contentItemCache);
    if (newContentItemCache[contentItemId]) {
      delete newContentItemCache[contentItemId];
    }
    setContentItemCache(newContentItemCache);
  };

  const runScan = async (force = false) => {
    setScanState("loading");
    setScanProgress(null);
    setSyncComplete(false);
    activeScanObserved.current = false;
    try {
      const controller = new AbortController();
      const timeout = setTimeout(() => controller.abort(), 5000);
      let followExisting;
      try {
        followExisting = await shouldFollowScan(async () => {
          const response = await api.getScanStatus(instanceInfo.course.id, controller.signal);
          if (!response.ok) throw new Error(`HTTP ${response.status}`);
          return await response.json();
        }, () => activeScanObserved.current);
      } finally {
        clearTimeout(timeout);
      }
      if (followExisting) {
        setScanState("following");
        return;
      }
      const response = await (force ? fullRescan() : scanCourse());
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const data = await response.json();
      if (data.data?.scanInProgress) {
        setScanState("following");
        return;
      }
      handleNewReport(data);
    } catch (error) {
      console.error("Error scanning course:", error);
      setScanState("error");
      setSyncComplete(true);
    }
  };

  const handleFullCourseRescan = () => {
    if (scanState !== "loading") runScan(true);
  };

  const addSettingsClasses = () => {
    let body = document.getElementsByTagName('body')[0]
    if (body) {
      let classes = ''
      classes += preferences.fontSize || DEFAULT_USER_SETTINGS.FONT_SIZE
      classes += ' '
      classes += preferences.fontFamily || DEFAULT_USER_SETTINGS.FONT_FAMILY
      if (preferences.darkMode) {
        classes += ' dark-mode'
      }
      body.className = classes
      body.lang = preferences.lang || DEFAULT_USER_SETTINGS.LANGUAGE
      body.style.setProperty('--text-spacing-percent', Number(textSpacing))
    }
  }

  // Every time the translation function changes, we need to recompute the page visibility listener.
  useEffect(() => {
    const handleVisibilityChange = () => {
      if (document.hidden) {
        console.warn("UDOIT has lost focus. Course content may be changed.");
      } else {
        // There is probably a case for checking the page you're currently editing to make sure that there weren't any changes in the LMS.
        // For now, just let the user know that they should refresh if they made changes.
        addMessage({
          message: t("msg.return_focus"),
          severity: "info",
          visible: true,
        });
      }
    };

    document.addEventListener("visibilitychange", handleVisibilityChange);

    return () => {
      document.removeEventListener("visibilitychange", handleVisibilityChange);
    };
  }, [t]);

  useEffect(() => {
    const script = document.createElement('script');
    script.src = '../udoit/build/static/tinymce/tinymce.min.js';
    script.async = true;
    document.body.appendChild(script);
    addSettingsClasses();
  }, []);

  useEffect(() => {
    addSettingsClasses();
  }, [preferences, textSpacing]);

  useEffect(() => {
    runScan();
  }, [initialData.report, scanCourse]);

  useEffect(() => {
    if (scanState !== "loading" && scanState !== "following") return;
    let active = true;
    let polling = false;
    let failures = 0;
    const poll = async () => {
      if (polling) return;
      polling = true;
      try {
        const response = await api.getScanStatus(instanceInfo.course.id);
        if (!response.ok) throw new Error(`HTTP ${response.status}`);
        const data = await response.json();
        if (!active) return;
        if (!["idle", "running", "complete", "failed"].includes(data.status)) {
          throw new Error("Invalid scan status");
        }
        if (data.active === true) activeScanObserved.current = true;
        if (data.status === "running") setScanProgress(data);
        if (scanState === "following") {
          if (data.active === true) {
            failures = 0;
            return;
          }
          if (data.status === "complete") {
            const reportData = data;
            if (active) {
              handleNewReport(reportData);
              setScanState("success");
            }
          } else if (data.status === "failed" || data.active === false) {
            throw new Error("The scan did not complete");
          }
        }
        failures = 0;
      } catch (error) {
        if (active && scanState === "following" && ++failures >= 3) {
          console.error("Error following course scan:", error);
          setScanState("error");
          setSyncComplete(true);
        }
      } finally {
        polling = false;
      }
    };
    poll();
    const timer = setInterval(poll, 2000);
    return () => { active = false; clearInterval(timer); };
  }, [scanState, instanceInfo.course.id]);

  useEffect(() => {
    const processServerResponse = (response) => {
      if (!response.ok) processServerError(response);
    }

    api.addResponseListener(processServerResponse);

    return () => {
      api.removeResponseListener(processServerResponse);
    }
  }, [api]);

  useEffect(() => {
    api.setInstanceInfo(instanceInfo);
  }, [instanceInfo]);

  return (
    <div
      id="app-container"
      style={{ "--text-spacing-percent": Number(textSpacing) }}
    >
      {!welcomeClosed ? (
        <WelcomePage
          t={t}
          instanceInfo={instanceInfo}
          preferences={preferences}
          syncComplete={syncComplete}
          scanState={scanState}
          scanProgress={scanProgress}
          retryScan={() => runScan()}
          hasNewReport={hasNewReport}
          setWelcomeClosed={setWelcomeClosed}
        />
      ) : (
        <>
          <Header
            t={t}
            preferences={preferences}
            modalActive={modalActive}
            navigation={navigation}
            handleNavigation={handleNavigation}
            syncComplete={syncComplete}
          />
          <main
            role="main"
            id="main-content"
            aria-labelledby="pageTitle"
            tabIndex="-1"
             >
            {scanState === "error" && (
              <div role="alert">
                <p>{t('scan.error.previous_report')}</p>
                <button className="btn-secondary" onClick={handleFullCourseRescan}>{t('scan.error.retry')}</button>
              </div>
            )}
            {"summary" === navigation && (
              <HomePage
                t={t}
                preferences={preferences}
                report={report}
                hasNewReport={hasNewReport}
                quickIssues={quickIssues}
                sessionIssues={sessionIssues}
                syncComplete={syncComplete}
                scanProgress={scanProgress}
                handleFullCourseRescan={handleFullCourseRescan}
              />
            )}
            {"fixIssues" === navigation && (
              <FixIssuesPage
                t={t}
                instanceInfo={instanceInfo}
                preferences={preferences}
                initialSeverity={initialSeverity}
                initialSearchTerm={initialSearchTerm}
                contentItemCache={contentItemCache}
                addContentItemToCache={addContentItemToCache}
                report={report}
                sections={sections}
                processNewReport={processNewReport}
                addMessage={addMessage}
                handleNavigation={handleNavigation}
                sessionIssues={sessionIssues}
                updateSessionIssue={updateSessionIssue}
                setModalActive={setModalActive}
              />
            )}
            {"reviewFiles" === navigation && (
              <ReviewFilesPage
                t={t}
                instanceInfo={instanceInfo}
                preferences={preferences}
                contentItemCache={contentItemCache}
                addContentItemToCache={addContentItemToCache}
                report={report}
                sections={sections}
                processNewReport={processNewReport}
                addMessage={addMessage}
                handleNavigation={handleNavigation}
                sessionFiles={sessionFiles}
                updateSessionFiles={updateSessionFiles}
                setModalActive={setModalActive}
              />
            )}
            {"reports" === navigation && (
              <ReportsPage
                t={t}
                preferences={preferences}
                instanceInfo={instanceInfo}
                report={report}
                quickSearchTerm={quickSearchTerm}
              />
            )}
            {"settings" === navigation && (
              <SettingsPage
                t={t}
                instanceInfo={instanceInfo}
                preferences={preferences}
                updateUserPreferences={updateUserPreferences}
                syncComplete={syncComplete}
                handleFullCourseRescan={handleFullCourseRescan}
                textSpacing={textSpacing}
                setTextSpacing={setTextSpacing}
              />
            )}
            {('modal' === navigation) && (
              <div className="modal">
                {modal}
              </div>
            )}
          </main>
        </>
      )}
      <MessageTray
        t={t}
        preferences={preferences}
        nextMessage={nextMessage}
      />
    </div>
  );
}
