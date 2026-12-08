import React from 'react'

export function scanProgressMessage(t, progress) {
  const phase = progress?.phase
  const total = Number(progress?.total || 0)
  const completed = Number(progress?.completed || 0)
  const fetchPhases = ['syllabus', 'announcement', 'assignment', 'discussion', 'file', 'module', 'page', 'quiz']
  const fetchType = phase?.startsWith('fetch_') ? phase.slice(6) : null
  return phase === 'scanning'
    ? t('scan.progress.items', { completed, total })
    : phase === 'reporting'
      ? t('scan.progress.reporting')
      : fetchPhases.includes(fetchType)
        ? t(`scan.progress.fetch_${fetchType}`)
        : t('scan.progress.fetching')
}

export default function ScanProgress({ t, progress }) {
  const phase = progress?.phase
  const total = Number(progress?.total || 0)
  const completed = Number(progress?.completed || 0)
  const message = scanProgressMessage(t, progress)
  return (
    <div className="scan-progress scanner-container w-100 flex-column justify-content-center gap-2">
      <div className="scan-progress__status" role="status" aria-live="polite">{message}</div>
      <div
        className="loader"
        role="progressbar"
        aria-label={t('scan.progress.label')}
        {...(phase === 'scanning' && total > 0
          ? { 'aria-valuenow': completed, 'aria-valuemin': 0, 'aria-valuemax': total }
          : {})}
      />
      <p className="scan-progress__hint subtext">{t('scan.progress.long_course')}</p>
    </div>
  )
}
