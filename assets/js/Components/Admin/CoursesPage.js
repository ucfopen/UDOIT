import React, { useState, useEffect } from "react";
import SortableTable from "../Widgets/SortableTable";
import { api } from "../../Services/Api";
import SummaryIcon from "../Icons/SummaryIcon";
import ReportIcon from "../Icons/ReportIcon";

const EMPTY_COURSES = [];

export default function CoursePage({
  t,
  courses,
  tableSettings,
  handleTableSettings,
  pagination,
  handleReportClick,
  fetchReportsIssues,
}) {
  const [filteredCourses, setFilteredCourses] = useState([]);
  const courseList = Array.isArray(courses) ? courses : EMPTY_COURSES;
  const headers = [
    {
      id: "courseName",
      text: t("report.header.course_name"),
      alignText: "center",
    },
    { id: "instructors", text: t("admin.dashboard.header.instructors"), alignText: "center" },
    {
      id: "lastUpdated",
      text: t("report.header.last_scanned"),
      alignText: "center",
    },
    { id: "barriers", text: t("report.header.issues"), alignText: "center" },
    {
      id: "potentialBarriers",
      text: t("report.header.potential"),
      alignText: "center",
      sortable: false,
    },
    {
      id: "issuesFixed",
      text: t("report.header.items_fixed"),
      alignText: "center",
      sortable: false,
    },
    {
      id: "issuesReviewed",
      text: t("report.header.items_resolved"),
      alignText: "center",
      sortable: false,
    },
    {
      id: "reviewedFiles",
      text: t("report.header.files_reviewed"),
      alignText: "center",
      sortable: false,
    },
    { id: "action", text: "", alignText: "end" },
  ];

  useEffect(() => {
    let tempFilteredCourses = [];

    courseList.forEach((course) => {
      if (!course || typeof course !== "object") {
        return;
      }
      const names = Array.isArray(course.instructors)
        ? course.instructors
        : [];
      const hasReport =
        course.hasReport || (course.latestReport && course.latestReport.id);
      const publicUrl =
        course.publicUrl !== "---" && course.publicUrl !== "-"
          ? course.publicUrl
          : null;
      const scanCounts = course.latestReport?.scanCounts || {};
      const barriers = scanCounts.errors || 0;
      let row = {
        id: course.id,
        course,
        courseName: publicUrl ? (
          <a href={publicUrl} target="_blank" rel="noopener noreferrer">
            {course.title}
          </a>
        ) : (
          course.title
        ),
        instructors: names.length ? names.join(", ") : "---",
        courseTitle: course.title,
        lastUpdated: course.lastUpdated || "---",
        barriers: hasReport && course.latestReport ? course.latestReport.issues : "---",
        potentialBarriers:
          hasReport && course.latestReport
            ? course.latestReport.potentialIssues
            : "---",
        contentFixed:
          hasReport && course.latestReport
            ? (course.latestReport.issuesFixed || 0) + (course.latestReport.potentialIssuesFixed || 0)
            : "---",
        contentResolved:
          hasReport && course.latestReport
            ? (course.latestReport.issuesReviewed || 0) + (course.latestReport.potentialIssuesReviewed || 0)
            : "---",
        filesReviewed:
          hasReport && course.latestReport
            ? course.latestReport.filesReviewed
            : "---",
        action: (
          <div className="flex-row gap-1">
            <button
              key={`reportButton${course.id}`}
              onClick={() => {
                hasReport && handleReportClick(course);
              }}
              textalign="center"
              className={`btn btn-text btn-icon-only ${!hasReport ? "btn-disabled" : ""}`}
              disabled={!hasReport}
              title={
                hasReport
                  ? t("report.button.view_report")
                  : t("report.button.no_report")
              }
              aria-label={
                hasReport
                  ? t("report.button.view_report")
                  : t("report.button.no_report")
              }
            >
              <ReportIcon className="icon-md" />
            </button>
          </div>
        ),
      };
      tempFilteredCourses.push({ ...(course.latestReport || {}), ...row });
    });

    setFilteredCourses(tempFilteredCourses);
  }, [courseList]);

  const getCombinedCourse = async () => {
    const reportIssues = await fetchReportsIssues();
    const reports = Array.isArray(reportIssues?.reports) ? reportIssues.reports : [];
    const issues = Array.isArray(reportIssues?.issues) ? reportIssues.issues : [];
    return {
      title: "All Courses",
      instructors: [],
      allReports: reports.flat().filter(Boolean),
      issues: issues.flat().filter(Boolean),
    };
  };

  return (
    <div className="report-page-container scrollable">
      <div className="flex-row justify-content-center mt-3 mb-3">
        <h1 className="mt-0 mb-0 primary-dark">{t("report.header.courses")}</h1>
      </div>
      {courseList.length === 0 || filteredCourses.length === 0 ? (
        <div className="flex-column mt-3">
          <div className="flex-row justify-content-center">
            <h2 className="mt-0 mb-0">{t("report.label.no_results")}</h2>
          </div>
          <div className="flex-row justify-content-center mt-2">
            <div className="mt-0 mb-0">{t("report.msg.no_results")}</div>
          </div>
        </div>
      ) : (
        <>
          <div
            style={{
              overflowX: "auto",
              overflowY: "visible",
              flex: "1 1 auto",
            }}
          >
            <SortableTable
              t={t}
              caption=""
              headers={headers}
              rows={filteredCourses}
              tableSettings={tableSettings}
              handleTableSettings={handleTableSettings}
              totalRows={pagination?.total || 0}
              serverSidePagination={true}
            />
          </div>
          <div className="flex-row justify-content-end mt-3 mb-2">
            <button
              className="btn btn-primary flex-row justify-content-center"
              onClick={async () => {
                const combinedCourse = await getCombinedCourse();
                handleReportClick(combinedCourse);
              }}
            >
              <ReportIcon className="icon-md me-2" />
              <div className="flex-column justify-content-center">
                {t("report.button.view_all_report")}
              </div>
            </button>
          </div>
        </>
      )}
    </div>
  );
}
