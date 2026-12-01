import { describe, expect, it } from 'vitest'
import { largoNota, MAX_NOTA, revisionRegistrada } from './events'

const UUID_V7 = /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

describe('revisionRegistrada', () => {
  it('arma el sobre completo con device_id web, v1 y ts del navegador', () => {
    const e = revisionRegistrada('2026-11-23', 'Responder a la primera')
    expect(e.id).toMatch(UUID_V7)
    expect(e.user_id).toBe('u1')
    expect(e.device_id).toBe('web')
    expect(e.type).toBe('revision_semanal_registrada')
    expect(e.v).toBe(1)
    expect(Number.isNaN(Date.parse(e.ts))).toBe(false)
    expect(e.payload).toEqual({ semana: '2026-11-23', nota: 'Responder a la primera' })
    expect(Object.keys(e).sort()).toEqual(
      ['device_id', 'id', 'payload', 'ts', 'type', 'user_id', 'v'].sort(),
    )
  })

  it('semana siempre es el lunes', () => {
    expect(revisionRegistrada('2026-11-26', '').payload.semana).toBe('2026-11-23')
    expect(revisionRegistrada('2026-11-29', '').payload.semana).toBe('2026-11-23')
    expect(revisionRegistrada('2026-11-30', '').payload.semana).toBe('2026-11-30')
  })

  it('acepta una nota vacía (revisada sin intención)', () => {
    expect(revisionRegistrada('2026-11-23', '').payload).toEqual({ semana: '2026-11-23', nota: '' })
  })

  it('respeta un ts dado', () => {
    expect(revisionRegistrada('2026-11-23', 'x', { ts: '2026-11-28T14:00:00Z' }).ts).toBe(
      '2026-11-28T14:00:00Z',
    )
  })

  it('acepta 2000 puntos de código y rechaza 2001', () => {
    expect(() => revisionRegistrada('2026-11-23', '😀'.repeat(MAX_NOTA))).not.toThrow()
    expect(() => revisionRegistrada('2026-11-23', 'a'.repeat(MAX_NOTA + 1))).toThrow(RangeError)
  })
})

describe('largoNota', () => {
  it('cuenta puntos de código como el maxLength del schema', () => {
    expect(largoNota('')).toBe(0)
    expect(largoNota('hola')).toBe(4)
    expect(largoNota('😀😀')).toBe(2)
  })
})
