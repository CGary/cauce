// Formato de presentación. Todos los números vienen de P1; aquí solo se escriben en palabras.

const numero = new Intl.NumberFormat('es', { maximumFractionDigits: 1 })

/** Mediana en segundos → «45 s», «10,5 s», «2 min 5 s»; `null` → «—». */
export function formatSegundos(segundos: number | null): string {
  if (segundos === null) return '—'
  if (segundos < 60) return `${numero.format(segundos)} s`
  const min = Math.floor(segundos / 60)
  const resto = Math.round((segundos - min * 60) * 10) / 10
  return resto === 0 ? `${min} min` : `${min} min ${numero.format(resto)} s`
}

/** Minutos → «45 min», «2 h», «3 h 45 min». */
export function formatMinutos(minutos: number): string {
  if (minutos < 60) return `${minutos} min`
  const h = Math.floor(minutos / 60)
  const m = minutos % 60
  return m === 0 ? `${h} h` : `${h} h ${m} min`
}

/**
 * Cambio contra la semana anterior: «+2», «−3» o «igual». Con `duracion`, la diferencia se
 * escribe en horas y minutos («+1 h 30 min»).
 */
export function formatCambio(actual: number, anterior: number, duracion = false): string {
  const diff = actual - anterior
  if (diff === 0) return 'igual'
  const valor = duracion ? formatMinutos(Math.abs(diff)) : String(Math.abs(diff))
  return `${diff > 0 ? '+' : '−'}${valor}`
}

/** «Semana anterior: 3 (−1)». */
export function textoAnterior(actual: number, anterior: number, duracion = false): string {
  const valor = duracion ? formatMinutos(anterior) : String(anterior)
  return `Semana anterior: ${valor} (${formatCambio(actual, anterior, duracion)})`
}

const diaMes = new Intl.DateTimeFormat('es', { weekday: 'short', day: 'numeric', month: 'short' })
const diaMesAnio = new Intl.DateTimeFormat('es', {
  weekday: 'short',
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})

/**
 * Rango local de la semana a partir de `desde` y `hasta` (RFC 3339, `hasta` exclusivo):
 * «lun 23 nov – dom 29 nov 2026».
 */
export function formatRangoSemana(desde: string, hasta: string): string {
  const fin = new Date(Date.parse(hasta) - 1)
  return `${diaMes.format(new Date(desde))} – ${diaMesAnio.format(fin)}`
}

function fechaLocal(fecha: string): Date {
  const [y, m, d] = fecha.split('-').map(Number)
  return new Date(y ?? 1970, (m ?? 1) - 1, d ?? 1)
}

const diaSemana = new Intl.DateTimeFormat('es', { weekday: 'short' })
const diaLargo = new Intl.DateTimeFormat('es', { weekday: 'long', day: 'numeric', month: 'long' })

/** `AAAA-MM-DD` → «lun». */
export function formatDiaCorto(fecha: string): string {
  return diaSemana.format(fechaLocal(fecha)).replace('.', '')
}

/** `AAAA-MM-DD` → «lunes, 16 de noviembre». */
export function formatDiaLargo(fecha: string): string {
  return diaLargo.format(fechaLocal(fecha))
}

const TIPOS: Record<string, string> = { remedio: 'Remedio', reunion: 'Reunión', otro: 'Otro' }

export function formatTipo(tipo: string | null): string {
  if (tipo === null) return '—'
  return TIPOS[tipo] ?? tipo
}

/** Título de una fila de `por_alarma`; sin estado conocido, el id. */
export function tituloAlarma(row: { titulo: string | null; alarma_id: string }): string {
  return row.titulo ?? `Sin título (${row.alarma_id})`
}

/** «1 reunión», «3 reuniones». */
export function plural(n: number, uno: string, varios: string): string {
  return `${n} ${n === 1 ? uno : varios}`
}

/** Ancho relativo (0..100) de una barra frente al máximo de la serie. Solo escala visual. */
export function anchoBarra(valor: number, maximo: number): number {
  if (maximo <= 0) return 0
  return Math.round((valor / maximo) * 100)
}
