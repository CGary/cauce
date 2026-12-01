import { http, HttpResponse } from 'msw'
// Datos del mock = valores `expected` de los fixtures del contrato. La semana actual combina
// varios casos (alarmas de caso_04, reuniones de caso_08, anterior de caso_10, notas de caso_12)
// para que el modo mock muestre todas las secciones; cualquier otra semana es caso_01 (vacía).
import atencion from '../../../../schema/features/revision_semanal/fixtures/resumen_semana/caso_04_atencion_umbral.json'
import solapadas from '../../../../schema/features/revision_semanal/fixtures/resumen_semana/caso_08_reuniones_solapadas.json'
import anterior from '../../../../schema/features/revision_semanal/fixtures/resumen_semana/caso_10_semana_anterior.json'
import notas from '../../../../schema/features/revision_semanal/fixtures/resumen_semana/caso_12_nota_anterior_y_vacia.json'
import vacia from '../../../../schema/features/revision_semanal/fixtures/resumen_semana/caso_01_semana_vacia.json'
import { lunes, sumarDias } from './dates'
import type { ResumenSemana } from './types'

export const resumenActual: ResumenSemana = {
  ...(atencion.expected as ResumenSemana),
  reuniones: solapadas.expected.reuniones,
  anterior: anterior.expected.anterior,
  nota: null,
  nota_anterior: notas.expected.nota_anterior,
}

const DIA_MS = 86_400_000

/** La semana vacía de caso_01 corrida a otro lunes (solo para navegar en modo mock). */
function semanaVaciaEn(semana: string): ResumenSemana {
  const base = vacia.expected as ResumenSemana
  const dias = Math.round((Date.parse(semana) - Date.parse(base.semana)) / DIA_MS)
  const correr = (iso: string) =>
    new Date(Date.parse(iso) + dias * DIA_MS).toISOString().replace('.000Z', 'Z')
  return {
    ...base,
    semana,
    desde: correr(base.desde),
    hasta: correr(base.hasta),
    en_curso: false,
    reuniones: {
      ...base.reuniones,
      por_dia: base.reuniones.por_dia.map((d) => ({ ...d, fecha: sumarDias(d.fecha, dias) })),
    },
  }
}

export const revisionSemanalHandlers = [
  http.get('*/api/projections/revision_semanal/resumen_semana', ({ request }) => {
    const semana = new URL(request.url).searchParams.get('semana')
    if (semana === null || lunes(semana) === resumenActual.semana) {
      return HttpResponse.json(resumenActual)
    }
    return HttpResponse.json(semanaVaciaEn(lunes(semana)))
  }),
]
