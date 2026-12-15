import { useCallback, useEffect, useRef, useState } from 'react'
import * as justificationService from '../services/justificationService'
import { getErrorMessage } from '../utils/errorMessage'
import type { Justification, JustificationPayload } from '../types/api'

/** Lista própria e, para quem decide (ADMIN/MANAGER), a fila de pendências da equipe. */
export function useJustifications(canDecide: boolean) {
  const [own, setOwn] = useState<Justification[]>([])
  const [pending, setPending] = useState<Justification[]>([])
  const [isLoading, setIsLoading] = useState(true)
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const startedRef = useRef(false)

  const load = useCallback(async () => {
    setIsLoading(true)
    try {
      const [ownResponse, pendingResponse] = await Promise.all([
        justificationService.listOwnJustifications(),
        canDecide ? justificationService.listPendingJustifications() : Promise.resolve(null),
      ])
      setOwn(ownResponse.data ?? [])
      setPending(pendingResponse?.data ?? [])
    } catch (requestError) {
      setError(await getErrorMessage(requestError, 'Não foi possível carregar as justificativas.'))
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
    create: (payload: JustificationPayload) => run(() => justificationService.createJustification(payload), 'Não foi possível enviar a justificativa.'),
    approve: (id: string, minutes: number) => run(() => justificationService.approveJustification(id, minutes), 'Não foi possível aprovar.'),
    reject: (id: string, note?: string) => run(() => justificationService.rejectJustification(id, note), 'Não foi possível rejeitar.'),
  }
}
