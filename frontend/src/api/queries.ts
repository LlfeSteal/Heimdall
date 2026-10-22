// TanStack Query hooks. Refresh generations / entry counters live in the query keys so every refresh or
// re-entry is a fresh request (docs/conformance/screens.md §2).
import { QueryClient, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  getBlocked,
  getConfig,
  getDora,
  getDoraBreakdown,
  getDoraIncidents,
  getGroups,
  getIterations,
  getReports,
  getSprintBlocked,
} from './client'
import type { DoraMonths } from './types'

export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        refetchOnWindowFocus: false,
        refetchOnReconnect: false,
        // No browser-side freshness window: the backend's 5-minute cache is the only one (§14.1, ledger #18).
        // A mounted query is still never re-read just because its screen re-renders (§5.2).
        staleTime: 0,
      },
    },
  })
}

/** The configuration cannot change while the backend runs. */
export const useConfig = () => useQuery({ queryKey: ['config'], queryFn: getConfig, staleTime: Infinity })

/**
 * `gen` > 0 ⇒ the user asked for fresh data (Refresh / Retry) ⇒ `refresh=1` — for that request only: when the
 * list is shown again later and re-read, it goes through the backend cache like any other read.
 */
export function useGroups(gen: number) {
  const client = useQueryClient()
  const queryKey = ['groups', gen]
  return useQuery({
    queryKey,
    queryFn: () => getGroups(gen > 0 && client.getQueryData(queryKey) === undefined),
  })
}

/** `entry` changes every time a group is opened, so re-entering re-reads the list (§14.2). */
export const useIterations = (group: string, entry: number) =>
  useQuery({
    queryKey: ['iterations', group, entry],
    queryFn: () => getIterations(group),
  })

/**
 * The one per-group report read shared by chart, forecast history and score (§5.2). One request per group
 * entry and per review `Refresh` (`gen` > 0 ⇒ `refresh=1`); switching iteration keeps the same key.
 */
export const useReports = (group: string, entry: number, gen: number, enabled: boolean) =>
  useQuery({
    queryKey: ['reports', group, entry, gen],
    queryFn: () => getReports(group, gen > 0),
    enabled,
  })

/** The teams' blocked issues for the group list's badges (Amendment D); follows the list's Refresh. */
export const useBlocked = (gen: number) => useQuery({ queryKey: ['blocked', gen], queryFn: () => getBlocked(gen > 0) })

/**
 * The blocked issues of the selected sprint, under the burndown chart (Amendment D). Like the reports, one
 * request per group entry and per review Refresh (`gen` > 0 ⇒ `refresh=1`); each iteration has its own key.
 */
export const useSprintBlocked = (group: string, iteration: string | undefined, entry: number, gen: number) =>
  useQuery({
    queryKey: ['sprint-blocked', group, iteration, entry, gen],
    queryFn: () => getSprintBlocked(group, iteration!, gen > 0),
    enabled: !!iteration,
  })

/**
 * The Performance view's DORA reads (Amendment E): one key per group entry, range and Performance Refresh
 * generation (the view has its own, so the review's Refresh never re-reads them and theirs never re-reads the
 * reports). Like the group list, `refresh=1` goes with the first read of a freshly bumped key only: a later
 * re-read of that key (a zoom reopened, a round trip through `Iterations`) goes through the backend cache.
 */
function useDoraRead<T>(
  name: string,
  read: (group: string, months: DoraMonths, refresh: boolean) => Promise<T>,
  group: string,
  months: DoraMonths,
  entry: number,
  gen: number,
  enabled = true,
) {
  const client = useQueryClient()
  const queryKey = [name, group, months, entry, gen]
  return useQuery({
    queryKey,
    queryFn: () => read(group, months, gen > 0 && client.getQueryData(queryKey) === undefined),
    enabled,
  })
}

export const useDora = (group: string, months: DoraMonths, entry: number, gen: number) =>
  useDoraRead('dora', getDora, group, months, entry, gen)

/** The zoom's breakdown (E.6): read only while a zoom is open. */
export const useDoraBreakdown = (group: string, months: DoraMonths, entry: number, gen: number, enabled: boolean) =>
  useDoraRead('dora-breakdown', getDoraBreakdown, group, months, entry, gen, enabled)

/** The zoom's incidents (E.6): read only in the Time to restore service / Change failure rate zooms. */
export const useDoraIncidents = (group: string, months: DoraMonths, entry: number, gen: number, enabled: boolean) =>
  useDoraRead('dora-incidents', getDoraIncidents, group, months, entry, gen, enabled)
