import { apiRequest } from './api'
import type { ApiResponse, Justification, JustificationPayload } from '../types/api'

export const createJustification = (payload: JustificationPayload): Promise<ApiResponse<Justification>> =>
  apiRequest('/api/users/me/justifications', { method: 'POST', body: JSON.stringify(payload) })
export const listOwnJustifications = (): Promise<ApiResponse<Justification[]>> => apiRequest('/api/users/me/justifications')
export const listPendingJustifications = (): Promise<ApiResponse<Justification[]>> => apiRequest('/api/justifications/pending')
export const approveJustification = (id: string, approvedMinutes: number): Promise<ApiResponse<Justification>> =>
  apiRequest(`/api/justifications/${id}/approve`, { method: 'POST', body: JSON.stringify({ approvedMinutes }) })
export const rejectJustification = (id: string, note?: string): Promise<ApiResponse<Justification>> =>
  apiRequest(`/api/justifications/${id}/reject`, { method: 'POST', body: JSON.stringify(note ? { note } : {}) })
