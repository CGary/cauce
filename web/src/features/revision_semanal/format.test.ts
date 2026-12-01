import { describe, expect, it } from 'vitest'
import {
  anchoBarra,
  formatCambio,
  formatMinutos,
  formatSegundos,
  formatTipo,
  plural,
  textoAnterior,
  tituloAlarma,
} from './format'

describe('formatSegundos', () => {
  it('escribe la mediana en segundos o minutos', () => {
    expect(formatSegundos(null)).toBe('—')
    expect(formatSegundos(0)).toBe('0 s')
    expect(formatSegundos(10)).toBe('10 s')
    expect(formatSegundos(10.5)).toBe('10,5 s')
    expect(formatSegundos(60)).toBe('1 min')
    expect(formatSegundos(125)).toBe('2 min 5 s')
    expect(formatSegundos(90.5)).toBe('1 min 30,5 s')
  })
})

describe('formatMinutos', () => {
  it('pasa a horas desde 60', () => {
    expect(formatMinutos(0)).toBe('0 min')
    expect(formatMinutos(45)).toBe('45 min')
    expect(formatMinutos(120)).toBe('2 h')
    expect(formatMinutos(225)).toBe('3 h 45 min')
  })
})

describe('formatCambio / textoAnterior', () => {
  it('muestra el signo del cambio', () => {
    expect(formatCambio(3, 1)).toBe('+2')
    expect(formatCambio(1, 3)).toBe('−2')
    expect(formatCambio(2, 2)).toBe('igual')
    expect(formatCambio(15, 90, true)).toBe('−1 h 15 min')
  })

  it('arma la línea de comparación', () => {
    expect(textoAnterior(1, 3)).toBe('Semana anterior: 3 (−2)')
    expect(textoAnterior(15, 90, true)).toBe('Semana anterior: 1 h 30 min (−1 h 15 min)')
    expect(textoAnterior(0, 0)).toBe('Semana anterior: 0 (igual)')
  })
})

describe('otros', () => {
  it('formatTipo, tituloAlarma, plural y anchoBarra', () => {
    expect(formatTipo('remedio')).toBe('Remedio')
    expect(formatTipo('reunion')).toBe('Reunión')
    expect(formatTipo(null)).toBe('—')
    expect(formatTipo('nuevo')).toBe('nuevo')
    expect(tituloAlarma({ titulo: 'Agua', alarma_id: 'a1' })).toBe('Agua')
    expect(tituloAlarma({ titulo: null, alarma_id: 'a9' })).toBe('Sin título (a9)')
    expect(plural(1, 'reunión', 'reuniones')).toBe('1 reunión')
    expect(plural(0, 'reunión', 'reuniones')).toBe('0 reuniones')
    expect(anchoBarra(0, 0)).toBe(0)
    expect(anchoBarra(60, 165)).toBe(36)
    expect(anchoBarra(165, 165)).toBe(100)
  })
})
