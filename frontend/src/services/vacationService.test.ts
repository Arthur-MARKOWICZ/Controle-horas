import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  approveVacation, cancelVacation, createVacation, listOwnVacations, listPendingVacations, rejectVacation,
} from './vacationService'

function ok(data: unknown = null): Response {
  return new Response(JSON.stringify({ success: true, message: 'ok', data }), { status: 200, headers: { 'content-type': 'application/json' } })
}

describe('vacationService', () => {
  afterEach(() => { vi.unstubAllGlobals() })

  it('calls each endpoint with the contract of the API', async () => {
    const fetchMock = vi.fn().mockImplementation(async () => ok([]))
    vi.stubGlobal('fetch', fetchMock)
    await createVacation({ startDate: '2026-08-10', endDate: '2026-08-14', note: 'viagem' })
    await listOwnVacations()
    await listPendingVacations()
    await approveVacation('abc')
    await rejectVacation('abc', 'equipe reduzida')
    await rejectVacation('abc')
    await cancelVacation('abc')
    const calls = fetchMock.mock.calls.map(([url, init]) => [String(url), init.method ?? 'GET', init.body])
    expect(calls).toEqual([
      ['/api/users/me/vacations', 'POST', JSON.stringify({ startDate: '2026-08-10', endDate: '2026-08-14', note: 'viagem' })],
      ['/api/users/me/vacations', 'GET', undefined],
      ['/api/vacations/pending', 'GET', undefined],
      ['/api/vacations/abc/approve', 'POST', undefined],
      ['/api/vacations/abc/reject', 'POST', JSON.stringify({ note: 'equipe reduzida' })],
      ['/api/vacations/abc/reject', 'POST', '{}'],
      ['/api/vacations/abc/cancel', 'POST', undefined],
    ])
  })
})
