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
  const [hasNewReport, setHasNewReport] = useState(false);
  const [initialSeverity, setInitialSeverity] = useState("");
  const [initialSearchTerm, setInitialSearchTerm] = useState("");
  const [contentItemCache, setContentItemCache] = useState([]);
  const [sessionIssues, setSessionIssues] = useState({});
  const [sessionFiles, setSessionFiles] = useState({});
  const [welcomeClosed, setWelcomeClosed] = useState(false);
  const [modalActive, setModalActive] = useState(false);
  const sessionExpiredMessageShown = useRef(false);
  const sessionCheckInFlight = useRef(false);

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
        issues: tempReport.scanCounts.errors,
        potentialIssues: tempReport.scanCounts.potentials,
        unreviewedFiles: tempReport.scanCounts.files,
        reviewedFiles: tempReport.reviewedFiles,
        ignoredIssues: tempReport.ignoredIssues.map((issue) => issue.id),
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
    if (!data || !data.data) {
      setSyncComplete(true);
      setHasNewReport(false);
      return;
    }

    let newReport = report;
    let newHasNewReport = hasNewReport;
    if (data.messages) {
      data.messages.forEach((msg) => {
        if (msg.visible) {
          addMessage(msg);
        }
      });
    }
    if (data.data && data.data.id) {
      newReport = data.data;
      newHasNewReport = true;
    }
    setSyncComplete(true);
    setHasNewReport(newHasNewReport);

    if (newHasNewReport) {
      processNewReport(newReport);
    }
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

  const handleFullCourseRescan = () => {
    if (hasNewReport) {
      setHasNewReport(false);
      setSyncComplete(false);
      try {
        fullRescan()
          .then((responseStr) => {
            // Check for HTTP errors before parsing JSON
            if (!responseStr.ok) {
              return null;
            }
            return responseStr.json();
          })
          .then(handleNewReport);
      } catch (error) {
        addMessage({
          message: `${t("msg.sync.failed")}: ${t(error)}`,
          severity: "error",
          visible: true,
        });
        console.error("Error scanning course:", error);
      }
    }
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
    const handleVisibilityChange = async () => {
      if (document.hidden) {
        console.warn("UDOIT has lost focus. Course content may be changed.");
        return;
      }

      if (sessionExpiredMessageShown.current || sessionCheckInFlight.current) {
        return;
      }

      sessionCheckInFlight.current = true;

      try {
        const settingsUrl = new URL("api/settings", window.location.href);
        const response = await fetch(settingsUrl, {
          method: "GET",
          credentials: "include",
          headers: {
            "Content-Type": "application/json",
          },
        });

        console.log(response)

        if (response.status === 401) {
          sessionExpiredMessageShown.current = true;
          addMessage({
            message: t("msg.session.expired"),
            severity: "error",
            visible: true,
          });
          return;
        }
      } catch (error) {
        console.error("Failed to check UDOIT session:", error);
      } finally {
        sessionCheckInFlight.current = false;
      }

      // There is probably a case for checking the page you're currently editing to make sure that there weren't any changes in the LMS.
      // For now, just let the user know that they should refresh if they made changes.
      addMessage({
        message: t("msg.return_focus"),
        severity: "info",
        visible: true,
      });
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
    try {
      scanCourse()
        .then((responseStr) => {
          // Check for HTTP errors before parsing JSON
          if (!responseStr.ok) {
            return null;
          }
          return responseStr.json();
        })
        .then(handleNewReport);
    } catch (error) {
      addMessage({
        message: `${t("msg.sync.failed")}: ${t(error)}`,
        severity: "error",
        visible: true,
      });
      console.error("Error scanning course:", error);
    }
  }, [initialData.report, scanCourse]);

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
            {"summary" === navigation && (
              <HomePage
                t={t}
                preferences={preferences}
                report={report}
                hasNewReport={hasNewReport}
                quickIssues={quickIssues}
                sessionIssues={sessionIssues}
                syncComplete={syncComplete}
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
