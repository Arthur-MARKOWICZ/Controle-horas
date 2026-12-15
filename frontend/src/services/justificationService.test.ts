import { afterEach, describe, expect, it, vi } from 'vitest'
import { approveJustification, createJustification, listOwnJustifications, listPendingJustifications, rejectJustification } from './justificationService'

function ok(data: unknown = null): Response {
  return new Response(JSON.stringify({ success: true, message: 'ok', data }), { status: 200, headers: { 'content-type': 'application/json' } })
}

describe('justificationService', () => {
  afterEach(() => { vi.unstubAllGlobals() })

  it('calls each endpoint with the contract of the API', async () => {
    const fetchMock = vi.fn().mockImplementation(async () => ok([]))
    vi.stubGlobal('fetch', fetchMock)
    await createJustification({ date: '2026-07-13', text: 'consulta', requestedMinutes: 120 })
    await listOwnJustifications()
    await listPendingJustifications()
    await approveJustification('abc', 90)
    await rejectJustification('abc', 'sem comprovante')
    await rejectJustification('abc')
    const calls = fetchMock.mock.calls.map(([url, init]) => [String(url), init.method ?? 'GET', init.body])
    expect(calls).toEqual([
      ['/api/users/me/justifications', 'POST', JSON.stringify({ date: '2026-07-13', text: 'consulta', requestedMinutes: 120 })],
      ['/api/users/me/justifications', 'GET', undefined],
      ['/api/justifications/pending', 'GET', undefined],
      ['/api/justifications/abc/approve', 'POST', JSON.stringify({ approvedMinutes: 90 })],
      ['/api/justifications/abc/reject', 'POST', JSON.stringify({ note: 'sem comprovante' })],
      ['/api/justifications/abc/reject', 'POST', '{}'],
    ])
  })
})
