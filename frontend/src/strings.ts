// Every user-facing literal (SPEC §13 + Amendment A.4). Components must take wording from here only.

export const S = {
  productTitle: 'Heimdall',

  // Appearance switch (STYLEGUIDE.md §10)
  appearance: 'Appearance',
  appearanceAuto: 'Automatic',
  appearanceLight: 'Light',
  appearanceDark: 'Dark',

  // Screen 1 — group list (Amendment A.4 replaces guidance / nothing-eligible)
  groupGuidance: (term: string, root: string) => ({ before: `Select a ${term} under `, code: root, after: ' to view its iterations.' }),
  groupLoadingError: 'Loading error',
  retry: 'Retry',
  refresh: 'Refresh',
  noGroupHeading: (term: string) => `No ${term} found`,
  noGroupBody: (term: string, root: string) => ({
    before: `No ${term} with iteration data was found under `,
    code: root,
    after: '. Check that your token has access to the relevant groups.',
  }),
  availableGroups: (term: string, n: number) => `Available ${term}s (${n})`,

  // Screen 2 — iteration review
  backToGroups: (term: string) => `← Back to ${term}s`,
  iterationsHeading: 'Iterations',
  noIterations: (term: string) => `No iteration found for this ${term}.`,
  selectIteration: 'Select an iteration to display the charts.',
  loadingData: 'Loading data…',
  noBurnupData: 'No burnup data found for this iteration (check permissions or format).',
  dateRange: (start: string | null, due: string | null) => `${start ?? ''} → ${due ?? ''}`,

  // Amendment D — blocked issues (GitLab status)
  blockedHeading: (n: number) => `Blocked issues (${n})`,
  blockedCount: (blocked: number, open: number) => `${blocked} of ${open} open issue${open === 1 ? '' : 's'}`,
  noBlocked: 'No blocked issues in this sprint.',
  blockedStatuses: (statuses: string[]) => `Status ${statuses.map((s) => `“${s}”`).join(' or ')}`,
  blockedBadge: (n: number) => `${n} blocked`,
  openInGitLab: 'Open in GitLab',

  viewBurndown: 'Burndown',
  viewBurnup: 'Burnup',
  burndownTitle: 'Burndown Chart',
  burnupTitle: 'Burnup Chart',
  legendRemaining: 'Remaining',
  legendIdeal: 'Ideal',
  legendForecast: 'Forecast',
  legendCompleted: 'Completed',
  legendTotalScope: 'Total scope',

  // Burnup (Amendment B)
  burnupYAxis: 'Weight (pts)',
  burnupDoneLabel: (date: string) => `Done ≈ ${date}`,
  burnupOpenLabel: (points: string) => `${points} open`,
  burnupForecastDone: (date: string, daysBeforeDue: number) =>
    daysBeforeDue > 0
      ? `Forecast: all work done by ${date}, ${daysBeforeDue} ${daysBeforeDue === 1 ? 'day' : 'days'} before the due date.`
      : `Forecast: all work done by ${date}, on the due date.`,
  burnupForecastOpen: (points: string, due: string) => `Forecast: ${points} still open on the due date (${due}).`,
  burnupClosedOpen: (points: string, due: string) => `${points} left open on the due date (${due}).`,
  tooltipRemaining: (points: string) => `Remaining: ${points}`,
  tooltipComplete: (share: string) => `${share} complete`,

  summaryCompleted: 'Completed',
  summaryInProgress: 'In Progress',
  summaryOf: (part: string, whole: string) => `${part} of ${whole}`,

  metricsDeviation: 'Deviation:',
  metricsDiff: 'Diff:',
  metricsVsIdeal: 'vs ideal',

  // Predictability score (§11.3)
  scoreLoading: 'Predictability scores...',
  scoreCalculating: 'Calculating…',
  scoreError: (message: string) => `Error: ${message}`,
  scoreTimeout: 'Timeout exceeded (30s)',
  scoreNone: 'No score available',
  scoreNoData: 'No data available',
  scoreCompactHeading: 'Average over the last 4 sprints',
  scoreExpandedHeading: 'Predictability score',
  scoreAvgDeviation: 'Average deviation',
  scoreDeliveryDiff: 'Delivery diff.',
  scoreCompliant: 'Compliant sprints',
  scoreMedianVelocity: 'Median velocity',
  scoreUnderDelivered: 'Under-delivered',
  scoreOverDelivered: 'Over-delivered',
  scoreCompliantCaption: '(< 10% average deviation)',
  scoreVelocityCaption: 'Points delivered per sprint (median)',
  scoreAnalyzed: (n: number) => (n === 1 ? `${n} sprint` : `${n} sprints analyzed`),
  pts: 'pts',

  // Chart labels (§3.6, §9)
  toleranceLabel: 'Deviation +10 %',
  forecastLabel: (n: number) => `Deviation +${n} %`,

  // Annotations (§3.3–§3.5)
  annotationsHeading: (n: number) => `Annotations (${n})`,
  noAnnotations: 'No annotation for this iteration',
  byAuthor: (author: string) => `by ${author}`,
  edit: 'Edit',
  delete: 'Delete',
  cancel: 'Cancel',
  add: 'Add',
  addAnnotation: 'Add annotation',
  editAnnotation: 'Edit annotation',
  dialogDate: (date: string) => `Date: ${date}`,
  typeLabel: 'Type',
  typeInformation: 'Information',
  typeRisk: 'Risk',
  textPlaceholder: 'Explain the deviation...',
  unsavedPrompt: 'Unsaved changes will be lost. Continue?',
  helpHeading: 'How to use',
  helpClick: '- Click a point to annotate',
  helpLocal: '- Annotations stored locally',
  currentUser: 'Current User',

  // Amendment E — the team's Performance view (DORA metrics)
  modeIterations: 'Iterations',
  modePerformance: 'Performance', // also the breadcrumb's first part
  doraRangeOption: (months: number) => `${months} months`,
  doraMetric: {
    deploymentFrequency: 'Deployment frequency',
    leadTimeForChanges: 'Lead time for changes',
    timeToRestoreService: 'Time to restore service',
    changeFailureRate: 'Change failure rate',
  },
  doraLevel: { elite: 'Elite', high: 'High', medium: 'Medium', low: 'Low' },
  doraNoValue: '—',
  doraChange: (change: string, last: string, previous: string) => `${change} (${last} vs ${previous})`,
  doraMonthToDate: 'month to date',
  doraDeployments: (n: number) => `${n} deployment${n === 1 ? '' : 's'}`,
  doraIncidentRatio: (incidents: number, deployments: number) =>
    `${incidents} incident${incidents === 1 ? '' : 's'} / ${deployments} deployment${deployments === 1 ? '' : 's'}`,
  doraBreadcrumbSeparator: '›',
  doraWeekly: 'Weekly',
  doraMonthly: 'Monthly',
  doraAxisWeek: 'Week',
  doraAxisMonth: 'Month',
  doraBreakdown: 'Breakdown',
  doraSubteams: (term: string) => `Sub-${term}s`,
  doraProjects: 'Projects',
  doraLast180: 'Last 180 days',
  doraIncidents: 'Incidents', // the heading until the read has answered
  doraIncidentsHeading: (n: number) => `Incidents (${n})`,
  doraOpened: (date: string) => `Opened ${date}`,
  doraClosed: (date: string, duration: string) => `Closed ${date} · open ${duration}`,
  doraStillOpen: 'Still open',
  doraNoIncident: 'No incident in this period.',
  doraUnavailable: (term: string) =>
    `DORA metrics are not available for this ${term} (GitLab Ultimate and the Reporter role are required).`,
  doraNoDeployment: 'No production deployment in this period.',
  doraNoProject: 'No project with DORA data in this period.',
  doraPerDay: (v: string) => `${v}/day`,
  doraPerWeek: (v: string) => `${v}/week`,
  doraPerMonth: (v: string) => `${v}/month`,
  doraMinutes: (v: string) => `${v} min`,
  doraHours: (v: string) => `${v} h`,
  doraDays: (v: string) => `${v} d`,
  doraPercent: (v: string) => `${v} %`,
  /** English, fixed, never locale-dependent (E.7 labels). */
  doraMonthNames: ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'],
} as const
