import { buildEvent, type BuildEventOptions, type EventEnvelope } from '../../core/push'
import { lunes } from './dates'

export const TIPO_REVISION = 'revision_semanal_registrada'
export const V_REVISION = 1
/** Tope de `nota` en el schema (`maxLength`, cuenta puntos de código). */
export const MAX_NOTA = 2000

/** Largo de la nota como lo cuenta el schema: puntos de código, no unidades UTF-16. */
export function largoNota(nota: string): number {
  return [...nota].length
}

/**
 * Sobre de `revision_semanal_registrada` v1 (estado completo de la semana, SPEC §3).
 * `semana` se lleva siempre a su lunes; una nota vacía es válida (= revisada sin intención).
 */
export function revisionRegistrada(
  semana: string,
  nota: string,
  opts: BuildEventOptions = {},
): EventEnvelope {
  if (largoNota(nota) > MAX_NOTA) {
    throw new RangeError(`La nota pasa de ${MAX_NOTA} caracteres`)
  }
  return buildEvent(TIPO_REVISION, { semana: lunes(semana), nota }, { v: V_REVISION, ...opts })
}
