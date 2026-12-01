import { Card, SectionHeader } from '../../../core/ui'
import {
  anchoBarra,
  formatDiaCorto,
  formatDiaLargo,
  formatMinutos,
  plural,
  textoAnterior,
} from '../format'
import { Metric } from './Metric'
import type { ResumenAnterior, ResumenReuniones } from '../types'

/** Reuniones con hora del calendario propio: totales contra la semana anterior y barras por día. */
export function ReunionesResumen({
  reuniones,
  anterior,
}: {
  reuniones: ResumenReuniones
  anterior: ResumenAnterior
}) {
  const max = Math.max(0, ...reuniones.por_dia.map((d) => d.minutos))
  return (
    <Card className="flex flex-col gap-4">
      <SectionHeader
        title="Reuniones"
        description="Solo las de tu calendario, con hora, confirmadas y no rechazadas."
      />
      <div
        role="list"
        aria-label="Resumen de reuniones"
        className="grid grid-cols-2 gap-3 sm:grid-cols-3"
      >
        <div role="listitem">
          <Metric
            label="Reuniones"
            value={reuniones.cantidad}
            hint={textoAnterior(reuniones.cantidad, anterior.reuniones_cantidad)}
          />
        </div>
        <div role="listitem">
          <Metric
            label="Tiempo"
            value={formatMinutos(reuniones.minutos)}
            hint={textoAnterior(reuniones.minutos, anterior.reuniones_minutos, true)}
          />
        </div>
        <div role="listitem" className="col-span-2 sm:col-span-1">
          <Metric label="Se pisan" value={reuniones.solapes} hint="pares que se superponen" />
        </div>
      </div>
      <ul aria-label="Reuniones por día" className="flex flex-col gap-2">
        {reuniones.por_dia.map((dia) => (
          <li
            key={dia.fecha}
            aria-label={`${formatDiaLargo(dia.fecha)}: ${plural(dia.cantidad, 'reunión', 'reuniones')}, ${formatMinutos(dia.minutos)}`}
            className="grid grid-cols-[2.5rem_1fr_7.5rem] items-center gap-3"
          >
            <span className="text-caption font-medium capitalize text-muted">
              {formatDiaCorto(dia.fecha)}
            </span>
            <span className="h-3 overflow-hidden rounded-full bg-surface-2" aria-hidden="true">
              <span
                className="block h-full rounded-full bg-info"
                style={{ width: `${anchoBarra(dia.minutos, max)}%` }}
              />
            </span>
            <span className="text-right text-caption whitespace-nowrap tabular-nums">
              {dia.cantidad === 0 ? '—' : `${dia.cantidad} · ${formatMinutos(dia.minutos)}`}
            </span>
          </li>
        ))}
      </ul>
    </Card>
  )
}
