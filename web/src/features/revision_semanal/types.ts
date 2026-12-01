/** Fila de `por_alarma` en P1 `resumen_semana` (SPEC §4). */
export interface PorAlarma {
  alarma_id: string
  titulo: string | null
  tipo: string | null
  disparos: number
  hecho: number
  ignoradas: number
  mediana_segundos: number | null
  /** La alarma pide atención (2.5): se ignoró seguido. */
  atencion: boolean
}

export interface ResumenAlarmas {
  disparos: number
  hecho: number
  ignoradas: number
  sin_respuesta: number
  pospuestas: number
  mediana_segundos: number | null
  por_alarma: PorAlarma[]
}

export interface ReunionesDia {
  fecha: string
  cantidad: number
  minutos: number
}

export interface ResumenReuniones {
  cantidad: number
  minutos: number
  solapes: number
  /** Siempre 7 filas, de lunes a domingo. */
  por_dia: ReunionesDia[]
}

export interface ResumenAnterior {
  disparos: number
  ignoradas: number
  reuniones_cantidad: number
  reuniones_minutos: number
}

export interface Nota {
  texto: string
  registrada_at: string
}

export interface NotaAnterior extends Nota {
  semana: string
}

/** Salida de P1 `resumen_semana`, campo por campo de SPEC §4. */
export interface ResumenSemana {
  semana: string
  desde: string
  hasta: string
  en_curso: boolean
  alarmas: ResumenAlarmas
  reuniones: ResumenReuniones
  anterior: ResumenAnterior
  nota: Nota | null
  nota_anterior: NotaAnterior | null
}

export interface ResumenSemanaParams {
  tz: string
  /** `AAAA-MM-DD`; sin valor, el servidor usa la semana que contiene su reloj. */
  semana?: string
}
