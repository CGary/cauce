import { keepPreviousData, queryOptions } from '@tanstack/react-query'
import { projectionQuery } from '../../core/api'
import { usePushEvents } from '../../core/push'
import { revisionRegistrada } from './events'
import type { ResumenSemana, ResumenSemanaParams } from './types'

/** P1 `resumen_semana`: `tz` del navegador, sin `now`, y `semana` solo si el usuario navegó. */
export const resumenSemanaQuery = (params: ResumenSemanaParams) =>
  queryOptions({
    ...projectionQuery<ResumenSemana>('revision_semanal', 'resumen_semana', {
      tz: params.tz,
      semana: params.semana,
    }),
    // Al cambiar de semana se sigue viendo la anterior mientras llega la nueva.
    placeholderData: keepPreviousData,
  })

/**
 * Registra la revisión de una semana con el cliente de push compartido. Al confirmar, el
 * push invalida las proyecciones (P1 se vuelve a pedir) y el layout muestra el aviso del teléfono.
 */
export function useRegistrarRevision() {
  const push = usePushEvents()
  return {
    ...push,
    registrar: (semana: string, nota: string) =>
      push.mutateAsync([revisionRegistrada(semana, nota)]),
  }
}
