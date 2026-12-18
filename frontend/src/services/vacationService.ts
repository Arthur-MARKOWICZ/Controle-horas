import { apiRequest } from './api'
import type { ApiResponse, Vacation, VacationPayload } from '../types/api'

export const createVacation = (payload: VacationPayload): Promise<ApiResponse<Vacation>> =>
  apiRequest('/api/users/me/vacations', { method: 'POST', body: JSON.stringify(payload) })
export const listOwnVacations = (): Promise<ApiResponse<Vacation[]>> => apiRequest('/api/users/me/vacations')
export const listPendingVacations = (): Promise<ApiResponse<Vacation[]>> => apiRequest('/api/vacations/pending')
export const approveVacation = (id: string): Promise<ApiResponse<Vacation>> =>
  apiRequest(`/api/vacations/${id}/approve`, { method: 'POST' })
export const rejectVacation = (id: string, note?: string): Promise<ApiResponse<Vacation>> =>
  apiRequest(`/api/vacations/${id}/reject`, { method: 'POST', body: JSON.stringify(note ? { note } : {}) })
export const cancelVacation = (id: string): Promise<ApiResponse<Vacation>> =>
  apiRequest(`/api/vacations/${id}/cancel`, { method: 'POST' })
