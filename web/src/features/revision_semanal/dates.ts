// Aritmética de fechas de calendario (`AAAA-MM-DD`), sin zona: solo para navegar semanas
// y para garantizar que el evento lleve un lunes. No es lógica de proyección.

const FECHA = /^(\d{4})-(\d{2})-(\d{2})$/

function parse(fecha: string): Date {
  const m = FECHA.exec(fecha)
  if (!m) throw new Error(`Fecha inválida: ${fecha}`)
  const d = new Date(Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3])))
  if (d.toISOString().slice(0, 10) !== fecha) throw new Error(`Fecha inválida: ${fecha}`)
  return d
}

function format(d: Date): string {
  return d.toISOString().slice(0, 10)
}

export function esFecha(fecha: string): boolean {
  try {
    parse(fecha)
    return true
  } catch {
    return false
  }
}

/** `fecha` más `dias` días de calendario. */
export function sumarDias(fecha: string, dias: number): string {
  const d = parse(fecha)
  d.setUTCDate(d.getUTCDate() + dias)
  return format(d)
}

/** El lunes de la semana de `fecha` (lunes = la misma fecha). */
export function lunes(fecha: string): string {
  const d = parse(fecha)
  const desdeLunes = (d.getUTCDay() + 6) % 7
  d.setUTCDate(d.getUTCDate() - desdeLunes)
  return format(d)
}
