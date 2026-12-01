import { Button } from '../../../core/ui'

/** Navegación de semanas. «Semana siguiente» no pasa de la semana actual. */
export function WeekNav({
  rango,
  enCurso,
  puedeSiguiente,
  esActual,
  disabled,
  onAnterior,
  onSiguiente,
  onActual,
}: {
  rango: string | null
  enCurso: boolean
  puedeSiguiente: boolean
  esActual: boolean
  disabled: boolean
  onAnterior: () => void
  onSiguiente: () => void
  onActual: () => void
}) {
  return (
    <nav
      aria-label="Semanas"
      className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
    >
      <p className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="text-heading font-semibold first-letter:uppercase">{rango ?? '…'}</span>
        {rango && (
          <span className="text-caption text-muted">{enCurso ? 'En curso' : 'Cerrada'}</span>
        )}
      </p>
      {/* En el teléfono: anterior y siguiente en una fila, «Esta semana» debajo a lo ancho. */}
      <div className="grid grid-cols-2 gap-2 sm:flex">
        <Button onClick={onAnterior} disabled={disabled} className="whitespace-nowrap">
          <span aria-hidden="true">←</span> Semana anterior
        </Button>
        <Button
          onClick={onActual}
          disabled={disabled || esActual}
          className="order-last col-span-2 whitespace-nowrap sm:order-none"
        >
          Esta semana
        </Button>
        <Button
          onClick={onSiguiente}
          disabled={disabled || !puedeSiguiente}
          className="whitespace-nowrap"
        >
          Semana siguiente <span aria-hidden="true">→</span>
        </Button>
      </div>
    </nav>
  )
}
