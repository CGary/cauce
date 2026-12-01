import { Chip } from '../../../core/ui'
import { formatSegundos, formatTipo, tituloAlarma } from '../format'
import type { PorAlarma } from '../types'

const COLUMNAS = ['Alarma', 'Tipo', 'Sonó', 'Hecho', 'Ignorada', 'Mediana'] as const

/**
 * Una fila por alarma que sonó. Las que piden atención (P1 `atencion`) van resaltadas y lo
 * dicen en palabras: la señal no depende solo del color. El orden es el de P1.
 */
export function PorAlarmaTable({ rows }: { rows: PorAlarma[] }) {
  const num = 'px-3 py-3 text-right tabular-nums align-middle'
  return (
    <div className="overflow-x-auto">
      <table className="stack-table text-body">
        <caption className="sr-only">Alarmas de la semana</caption>
        <thead>
          <tr className="border-b border-line-strong text-left text-caption text-muted">
            {COLUMNAS.map((c, i) => (
              <th
                key={c}
                scope="col"
                className={`px-3 py-2 font-semibold ${i >= 2 ? 'text-right' : ''}`}
              >
                {c}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr
              key={row.alarma_id}
              data-atencion={row.atencion || undefined}
              className={`border-b border-line last:border-0 ${row.atencion ? 'bg-warning-soft' : ''}`}
            >
              <td data-label="Alarma" className="px-3 py-3 align-middle">
                <div className="flex flex-col items-end gap-1 sm:items-start">
                  <span className="font-medium">{tituloAlarma(row)}</span>
                  {row.atencion && <Chip tone="warn">Pide atención: la ignorás seguido</Chip>}
                </div>
              </td>
              <td data-label="Tipo" className="px-3 py-3 align-middle">
                {formatTipo(row.tipo)}
              </td>
              <td data-label="Sonó" className={num}>
                {row.disparos}
              </td>
              <td data-label="Hecho" className={num}>
                {row.hecho}
              </td>
              <td data-label="Ignorada" className={num}>
                {row.ignoradas}
              </td>
              <td data-label="Mediana" className={num}>
                {formatSegundos(row.mediana_segundos)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
