import { useCallback, useEffect, useRef, useState } from 'react'
import * as vacationService from '../services/vacationService'
import { getErrorMessage } from '../utils/errorMessage'
import type { Vacation, VacationPayload } from '../types/api'

/** Lista própria e, para quem decide (ADMIN/MANAGER), a fila de férias pendentes da equipe. */
export function useVacations(canDecide: boolean) {
  const [own, setOwn] = useState<Vacation[]>([])
  const [pending, setPending] = useState<Vacation[]>([])
  const [isLoading, setIsLoading] = useState(true)
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const startedRef = useRef(false)

  const load = useCallback(async () => {
    setIsLoading(true)
    try {
      const [ownResponse, pendingResponse] = await Promise.all([
        vacationService.listOwnVacations(),
        canDecide ? vacationService.listPendingVacations() : Promise.resolve(null),
      ])
      setOwn(ownResponse.data ?? [])
      setPending(pendingResponse?.data ?? [])
    } catch (requestError) {
      setError(await getErrorMessage(requestError, 'Não foi possível carregar as férias.'))
    } finally {
      setIsLoading(false)
    }
  }, [canDecide])

  useEffect(() => {
    if (startedRef.current) return
    startedRef.current = true
    void load()
  }, [load])

  const run = useCallback(async (action: () => Promise<{ message: string }>, fallback: string) => {
    setIsSubmitting(true)
    setError('')
    setMessage('')
    try {
      const response = await action()
      setMessage(response.message)
      await load()
      return true
    } catch (requestError) {
      setError(await getErrorMessage(requestError, fallback))
      return false
    } finally {
      setIsSubmitting(false)
    }
  }, [load])

  return {
    own, pending, isLoading, isSubmitting, error, message,
    create: (payload: VacationPayload) => run(() => vacationService.createVacation(payload), 'Não foi possível solicitar as férias.'),
    approve: (id: string) => run(() => vacationService.approveVacation(id), 'Não foi possível aprovar.'),
    reject: (id: string, note?: string) => run(() => vacationService.rejectVacation(id, note), 'Não foi possível rejeitar.'),
    cancel: (id: string) => run(() => vacationService.cancelVacation(id), 'Não foi possível cancelar.'),
  }
}
