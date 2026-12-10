import React, { useEffect, useState } from "react";
import DashboardCourseTable from "../Widgets/DashboardCourseTable";
import ProgressCircleCard from "../Widgets/ProgressCircleCard";
import ProgressBarsCard from "../Widgets/ProgressBarsCard";
import DashboardScanRuleTable from "../Widgets/DashboardScanRuleTable";
import InfoPopover from "../Widgets/InfoPopover";
import { formNameFromRule } from "../../Services/Ufixit";

const EMPTY_STATS = {};

export default function AdminDashboard({ t, dashboardStats, handleReportClick }) {
  const [scanRuleRanked, setScanRuleRanked] = useState([])
  const stats = dashboardStats && typeof dashboardStats === "object" ? dashboardStats : EMPTY_STATS;

  useEffect(() => {
    const tempRanked = []
    if(stats.scanRanked && typeof stats.scanRanked === "object"){
      for(const rule in stats.scanRanked){
        if(rule){ 
          const formName = formNameFromRule(rule);
          const label = formName === "review_only"
            ? t("report.label.unhandled") + rule
            : t(`form.${formName}.title`);

          tempRanked.push({
            normalizedRule: (
              <span className="issue-label">
                {label}
                <InfoPopover
                  t={t}
                  content={t(`form.${formName}.summary`)}
                />
              </span>
            ),
            normalizedRule_display: label,
            count: stats.scanRanked[rule] ?? 0
          })
        }
      }
      const sorted = tempRanked.sort((a,b) => b.count - a.count)
      for (const index in sorted){
        sorted[index].rank = Number(index) + 1;
      }
      setScanRuleRanked(sorted)
    } else {
      setScanRuleRanked(tempRanked)
    }
  }, [stats, t])


  if (stats.loading) {
    return <div className="p-3">{t("admin.status.loading_dashboard")}</div>;
  }

  const scanPercentage =
    stats.totalCourses > 0
      ? ((stats.scannedCourses || 0) / stats.totalCourses) * 100
      : 0;

  const instructorAdoption =
    stats.totalInstructors > 0
      ? ((stats.uniqueInstructorsUsingUdoit || 0) /
          stats.totalInstructors) *
        100
      : 0;

  const barrierProgressBars = [
    {
      label: t("admin.dashboard.issues_resolved"),
      value: stats.issueFixCount || 0,
      total: (stats.issueCount || 0) + (stats.issueFixCount || 0),
      type: "issue",
    },
    {
      label: t("admin.dashboard.potential_issues_resolved"),
      value: stats.potentialIssueFixCount || 0,
      total: (stats.potentialIssueCount || 0) + (stats.potentialIssueFixCount || 0),
      type: "potential",
    },
    {
      label: t("admin.dashboard.files_reviewed"),
      value: stats.fileReviewCount || 0,
      total: (stats.fileCount || 0) + (stats.fileReviewCount || 0),
      type: "file",
    },
  ]

  return (
    <div className="scrollable p-2 m-2">
      <div className="admin-dashboard-stats-grid mt-3">
          <ProgressCircleCard
            title={t("admin.dashboard.courses_using_udoit")}
            percent={scanPercentage}
            caption={t("admin.dashboard.courses_caption", {scanned: stats.scannedCourses || 0, total: stats.totalCourses || 0})}
            className="admin-dashboard-stat-card"/>
          <ProgressCircleCard
            title={t("admin.dashboard.instructor_adoption")}
            percent={instructorAdoption}
            caption={t("admin.dashboard.instructors_caption", {adopted: stats.uniqueInstructorsUsingUdoit || 0, total: stats.totalInstructors || 0})}
            className="admin-dashboard-stat-card"/>
          <ProgressBarsCard
            title={t("admin.dashboard.barrier_progress")}
            bars={barrierProgressBars}
            className="admin-dashboard-stat-card"/>
        </div>
        <div className="mt-4">
            <DashboardCourseTable
              t={t}
              courses={Array.isArray(stats.showcaseCourses) ? stats.showcaseCourses : []}
              handleReportClick={handleReportClick}
            />
        </div>
        <div className="mt-4">
           <DashboardScanRuleTable t={t} scanRuleRanked={scanRuleRanked} />
        </div>
    </div>
  );
} 
