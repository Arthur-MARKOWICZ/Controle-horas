export const USER_ROLES = ['ADMIN', 'MANAGER', 'USER'] as const
export type UserRole = typeof USER_ROLES[number]

export const CLOSE_REASONS = ['PAUSE', 'LUNCH', 'EXIT'] as const
export type CloseReason = typeof CLOSE_REASONS[number]

export const WORK_DAYS = ['MONDAY', 'TUESDAY', 'WEDNESDAY', 'THURSDAY', 'FRIDAY', 'SATURDAY', 'SUNDAY'] as const
export type WorkDay = typeof WORK_DAYS[number]

export const HOLIDAY_SCOPES = ['NATIONAL', 'SUBDIVISION', 'MUNICIPAL', 'COMPANY'] as const
export type HolidayScope = typeof HOLIDAY_SCOPES[number]

export const HOLIDAY_DAY_KINDS = ['HOLIDAY', 'OBSERVED', 'BRIDGE'] as const
/** HOLIDAY: the holiday itself. OBSERVED: the date its day off was moved to. BRIDGE: an extra day off next to it. */
export type HolidayDayKind = typeof HOLIDAY_DAY_KINDS[number]

export const HOLIDAY_SOURCES = ['NAGER', 'MANUAL'] as const
export type HolidaySource = typeof HOLIDAY_SOURCES[number]

export interface Holiday {
  id: string
  organizationId: string | null
  countryCode: string
  subdivisionCode: string | null
  date: string
  name: string
  scope: HolidayScope
  source: HolidaySource
}

export interface User {
  id: string
  name: string
  email: string
  passwordHash: string
  role: UserRole
  managerId: string | null
  managerName: string | null
  createdById: string | null
  dailyWorkloadMinutes: number
  standardEntryTime: string | null
  standardExitTime: string | null
  lunchEnabled: boolean
  lunchDurationMinutes: number
  workDays: WorkDay[]
  workStartDate: string | null
  hourBankMinutes: number
  workedDayTotals: WorkedDayTotals
  deactivatedAt: Date | null
  createdAt: Date
  updatedAt: Date
}

export interface WorkedDayTotals {
  total: number
  inSchedule: number
  outsideSchedule: number
}

export interface WorkLog {
  id: string
  userId: string
  entryAt: Date
  exitAt: Date | null
  closeReason: CloseReason | null
  createdAt: Date
  updatedAt: Date
}

export interface ApiResponse<T> {
  success: boolean
  message: string
  data: T | null
}

export function ok<T>(message: string, data: T): ApiResponse<T> {
  return { success: true, message, data }
}

export function normalizeWorkDays(value: string | null): WorkDay[] {
  if (!value) return []
  return value.split(',').filter((day): day is WorkDay => WORK_DAYS.includes(day as WorkDay))
}
