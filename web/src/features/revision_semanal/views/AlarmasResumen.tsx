import { Card, SectionHeader } from '../../../core/ui'
import { Metric } from './Metric'
import { formatSegundos, textoAnterior } from '../format'
import type { ResumenAlarmas, ResumenAnterior } from '../types'

/** Conteos de disparos de la semana; disparos e ignoradas se comparan con la anterior. */
export function AlarmasResumen({
  alarmas,
  anterior,
}: {
  alarmas: ResumenAlarmas
  anterior: ResumenAnterior
}) {
  return (
    <Card className="flex flex-col gap-4">
      <SectionHeader
        title="Alarmas"
        description="Cada vez que una alarma sonó en la semana, y qué respondiste al final."
      />
      <div
        role="list"
        aria-label="Resumen de alarmas"
        className="grid grid-cols-2 gap-3 sm:grid-cols-3"
      >
        <div role="listitem">
          <Metric
            label="Sonaron"
            value={alarmas.disparos}
            hint={textoAnterior(alarmas.disparos, anterior.disparos)}
          />
        </div>
        <div role="listitem">
          <Metric label="Hecho" value={alarmas.hecho} />
        </div>
        <div role="listitem">
          <Metric
            label="Ignoradas"
            value={alarmas.ignoradas}
            hint={textoAnterior(alarmas.ignoradas, anterior.ignoradas)}
          />
        </div>
        <div role="listitem">
          <Metric label="Sin respuesta" value={alarmas.sin_respuesta} />
        </div>
        <div role="listitem">
          <Metric label="Pospuestas" value={alarmas.pospuestas} hint="al menos una vez" />
        </div>
        <div role="listitem">
          <Metric
            label="Respuesta (mediana)"
            value={formatSegundos(alarmas.mediana_segundos)}
            hint="hasta marcar Hecho"
          />
        </div>
      </div>
    </Card>
  )
}
