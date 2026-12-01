export type AvisoOrigen = 'google' | 'cauce' | 'defecto'

export interface Aviso {
  origen: AvisoOrigen
  minutos_antes?: number
  hora?: string
  apagado?: true
}

/** Fila de P1 `reuniones_proximas`. */
export interface Reunion {
  reunion_id: string
  serie_id: string
  cuenta: string
  titulo: string
  inicio: string
  fin: string
  todo_el_dia: boolean
  aviso: Aviso
  aviso_en: string | null
  /** true si viene del calendario propio de la cuenta, no del de un colega (SPEC v4). */
  calendario_propio?: boolean
  /** Recordatorio de Google tal cual; lo hace sonar Google Calendar, no cauce. */
  recordatorio_google_min?: number | null
}

export interface ReunionesParams {
  tz: string
}
