import { describe, expect, it } from 'vitest'
import { esFecha, lunes, sumarDias } from './dates'

describe('lunes', () => {
  it.each([
    ['2026-11-23', '2026-11-23'], // lunes
    ['2026-11-26', '2026-11-23'], // jueves
    ['2026-11-29', '2026-11-23'], // domingo
    ['2027-01-01', '2026-12-28'], // cruza el año
    ['2024-03-03', '2024-02-26'], // cruza un febrero bisiesto
  ])('%s → %s', (fecha, esperado) => {
    expect(lunes(fecha)).toBe(esperado)
  })

  it('rechaza fechas inválidas', () => {
    expect(() => lunes('2026-02-30')).toThrow()
    expect(() => lunes('ayer')).toThrow()
  })
})

describe('sumarDias', () => {
  it('suma y resta semanas de calendario, aun con cambio de hora', () => {
    expect(sumarDias('2026-11-23', -7)).toBe('2026-11-16')
    expect(sumarDias('2026-11-23', 7)).toBe('2026-11-30')
    expect(sumarDias('2026-10-19', 7)).toBe('2026-10-26')
    expect(sumarDias('2026-12-28', 7)).toBe('2027-01-04')
  })
})

describe('esFecha', () => {
  it('acepta solo AAAA-MM-DD reales', () => {
    expect(esFecha('2026-11-23')).toBe(true)
    expect(esFecha('2026-13-01')).toBe(false)
    expect(esFecha('2026-11-23T00:00:00Z')).toBe(false)
    expect(esFecha('')).toBe(false)
  })
})
