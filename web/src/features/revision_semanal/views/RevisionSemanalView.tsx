import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { PushError } from '../../../core/push'
import { useNow } from '../../../core/sync'
import { browserTimeZone } from '../../../core/time'
import { Card, EmptyState, ErrorState, Page, SectionHeader, Spinner } from '../../../core/ui'
import { resumenSemanaQuery, useRegistrarRevision } from '../api'
import { esFecha, sumarDias } from '../dates'
import { formatRangoSemana } from '../format'
import { useDocumentTitle } from '../title'
import type { ResumenSemana } from '../types'
import { AlarmasResumen } from './AlarmasResumen'
import { NotaAnterior } from './NotaAnterior'
import { NotaForm } from './NotaForm'
import { PorAlarmaTable } from './PorAlarmaTable'
import { ReunionesResumen } from './ReunionesResumen'
import { WeekNav } from './WeekNav'

function semanaVacia(r: ResumenSemana): boolean {
  return r.alarmas.disparos === 0 && r.reuniones.cantidad === 0
}

export default function RevisionSemanalView() {
  useDocumentTitle('Revisión semanal')
  const tz = browserTimeZone()
  const now = useNow()
  const [searchParams, setSearchParams] = useSearchParams()
  const param = searchParams.get('semana')
  const semana = param !== null && esFecha(param) ? param : undefined
  const resumen = useQuery(resumenSemanaQuery({ tz, semana }))
  const revision = useRegistrarRevision()
  const [guardada, setGuardada] = useState<string | null>(null)

  const data = resumen.data
  const cambiando = resumen.isPlaceholderData
  const irA = (s: string | undefined) => {
    setGuardada(null)
    revision.reset()
    setSearchParams(s === undefined ? {} : { semana: s })
  }

  async function guardar(r: ResumenSemana, texto: string) {
    setGuardada(null)
    try {
      await revision.registrar(r.semana, texto)
      setGuardada(r.semana)
    } catch {
      // El error queda en revision.error y se muestra arriba del formulario.
    }
  }

  return (
    <Page
      title="Revisión semanal"
      description="Cómo te fue en la semana frente a la anterior, y tu intención para la que viene."
    >
      <WeekNav
        rango={data ? formatRangoSemana(data.desde, data.hasta) : null}
        enCurso={data?.en_curso ?? false}
        puedeSiguiente={data !== undefined && !data.en_curso && Date.parse(data.hasta) <= now}
        esActual={data ? data.en_curso : semana === undefined}
        disabled={!data || cambiando}
        onAnterior={() => data && irA(sumarDias(data.semana, -7))}
        onSiguiente={() => data && irA(sumarDias(data.semana, 7))}
        onActual={() => irA(undefined)}
      />
      {resumen.isPending && <Spinner />}
      {resumen.isError && (
        <ErrorState error={resumen.error} onRetry={() => void resumen.refetch()} />
      )}
      {data && (
        <div
          aria-busy={cambiando || undefined}
          className={`flex flex-col gap-6 ${cambiando ? 'opacity-60' : ''}`}
        >
          {semanaVacia(data) ? (
            <EmptyState
              title="Semana sin actividad"
              description="No sonó ninguna alarma ni hubo reuniones en tu calendario. Igual podés registrar la revisión."
            />
          ) : (
            <>
              <AlarmasResumen alarmas={data.alarmas} anterior={data.anterior} />
              {data.alarmas.por_alarma.length > 0 && (
                <Card className="flex flex-col gap-4">
                  <SectionHeader
                    title="Por alarma"
                    description="Primero las que piden atención: ignoradas al menos dos veces y en la mitad o más de las veces que sonaron."
                  />
                  <PorAlarmaTable rows={data.alarmas.por_alarma} />
                </Card>
              )}
              <ReunionesResumen reuniones={data.reuniones} anterior={data.anterior} />
            </>
          )}
          <Card className="flex flex-col gap-4">
            <SectionHeader title="Revisión" />
            <NotaAnterior nota={data.nota_anterior} />
            {guardada === data.semana && (
              <p
                role="status"
                className="rounded-control border border-success bg-success-soft px-4 py-3 font-medium text-success-ink"
              >
                <span aria-hidden="true">✓ </span>Revisión guardada.
              </p>
            )}
            {revision.isError && (
              <p
                role="alert"
                className="rounded-control border border-danger bg-danger-soft px-4 py-3 font-medium text-danger-ink"
              >
                {revision.error instanceof PushError
                  ? revision.error.message
                  : 'No se pudo guardar'}
              </p>
            )}
            <NotaForm
              key={data.semana}
              nota={data.nota}
              pending={revision.isPending}
              disabled={cambiando}
              onSubmit={(texto) => void guardar(data, texto)}
            />
          </Card>
        </div>
      )}
    </Page>
  )
}
