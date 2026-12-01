import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
// Datos = valores `expected` de los fixtures de P1 (SPEC §7).
import caso01 from '../../../../../schema/features/revision_semanal/fixtures/resumen_semana/caso_01_semana_vacia.json'
import caso04 from '../../../../../schema/features/revision_semanal/fixtures/resumen_semana/caso_04_atencion_umbral.json'
import caso08 from '../../../../../schema/features/revision_semanal/fixtures/resumen_semana/caso_08_reuniones_solapadas.json'
import caso10 from '../../../../../schema/features/revision_semanal/fixtures/resumen_semana/caso_10_semana_anterior.json'
import caso12 from '../../../../../schema/features/revision_semanal/fixtures/resumen_semana/caso_12_nota_anterior_y_vacia.json'
import { server } from '../../../mocks/node'
import { renderApp } from '../../../test/render'
import type { ResumenSemana } from '../types'

const URL_P1 = '*/api/projections/revision_semanal/resumen_semana'
const RUTA = '/revision_semanal/semana'

/** Sirve un resultado de P1 y guarda los params de cada pedido. */
function serve(respond: (params: URLSearchParams) => ResumenSemana) {
  const requests: URLSearchParams[] = []
  server.use(
    http.get(URL_P1, ({ request }) => {
      const params = new URL(request.url).searchParams
      requests.push(params)
      return HttpResponse.json(respond(params))
    }),
  )
  return requests
}

const fixture = (f: { expected: unknown }) => f.expected as ResumenSemana

/** caso_01 corrido una semana atrás: una semana cerrada, ya terminada. */
const semanaPasada: ResumenSemana = {
  ...fixture(caso01),
  semana: '2026-11-16',
  desde: '2026-11-16T04:00:00Z',
  hasta: '2026-11-23T04:00:00Z',
  en_curso: false,
}

interface PushBody {
  events: {
    id: string
    user_id: string
    device_id: string
    type: string
    v: number
    ts: string
    payload: Record<string, unknown>
  }[]
}

function capturePush() {
  let body: PushBody | undefined
  server.use(
    http.post('*/sync/push', async ({ request }) => {
      body = (await request.json()) as PushBody
      // server_seq por encima de lo que bajó el teléfono del mock (100): aviso «aún no lo recibe».
      return HttpResponse.json({ accepted: body.events.length, duplicates: 0, server_seq: 101 })
    }),
  )
  return () => body
}

/** La tarjeta Stat cuya etiqueta es `label`, dentro de los resúmenes de alarmas o reuniones. */
function statValue(label: string): HTMLElement {
  const items = ['Resumen de alarmas', 'Resumen de reuniones'].flatMap((name) => {
    const list = screen.queryByRole('list', { name })
    return list ? within(list).getAllByRole('listitem') : []
  })
  const item = items.find((el) => el.querySelector('span')?.textContent === label)
  if (!item) throw new Error(`sin stat ${label}`)
  return item
}

describe('RevisionSemanalView (P1)', () => {
  it('muestra los conteos de caso_04 y resalta las alarmas que piden atención', async () => {
    const requests = serve(() => fixture(caso04))
    renderApp(RUTA)
    const table = await screen.findByRole('table', { name: 'Alarmas de la semana' })
    expect(statValue('Sonaron')).toHaveTextContent('13')
    expect(statValue('Hecho')).toHaveTextContent('5')
    expect(statValue('Ignoradas')).toHaveTextContent('8')
    expect(statValue('Sin respuesta')).toHaveTextContent('0')
    expect(statValue('Pospuestas')).toHaveTextContent('0')
    expect(statValue('Respuesta (mediana)')).toHaveTextContent('10 s')

    const rows = within(table).getAllByRole('row').slice(1)
    expect(rows.map((r) => within(r).getAllByRole('cell')[0]!.textContent)).toEqual([
      'Bicicleta▲Pide atención: la ignorás seguido',
      'Agua▲Pide atención: la ignorás seguido',
      'Cena',
      'Dormir',
    ])
    expect(rows[0]).toHaveAttribute('data-atencion', 'true')
    expect(rows[0]).toHaveClass('bg-warning-soft')
    expect(rows[1]).toHaveAttribute('data-atencion', 'true')
    expect(rows[2]).not.toHaveAttribute('data-atencion')
    expect(rows[2]).not.toHaveClass('bg-warning-soft')
    expect(rows[0]).toHaveTextContent('Bicicleta')
    expect(
      within(rows[1]!)
        .getAllByRole('cell')
        .map((c) => c.textContent),
    ).toEqual(['Agua▲Pide atención: la ignorás seguido', 'Otro', '4', '2', '2', '10 s'])

    expect(requests[0]?.get('tz')).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone)
    expect(requests[0]?.has('now')).toBe(false)
    expect(requests[0]?.has('semana')).toBe(false)
  })

  it('compara con la semana anterior (caso_10)', async () => {
    serve(() => fixture(caso10))
    renderApp(RUTA)
    await screen.findByRole('table', { name: 'Alarmas de la semana' })
    expect(statValue('Sonaron')).toHaveTextContent('Semana anterior: 3 (−2)')
    expect(statValue('Ignoradas')).toHaveTextContent('Semana anterior: 2 (−2)')
    expect(statValue('Respuesta (mediana)')).toHaveTextContent('6 s')
    expect(statValue('Reuniones')).toHaveTextContent('1')
    expect(statValue('Reuniones')).toHaveTextContent('Semana anterior: 2 (−1)')
    expect(statValue('Tiempo')).toHaveTextContent('15 min')
    expect(statValue('Tiempo')).toHaveTextContent('Semana anterior: 1 h 30 min (−1 h 15 min)')
    const dias = within(screen.getByRole('list', { name: 'Reuniones por día' })).getAllByRole(
      'listitem',
    )
    expect(dias).toHaveLength(7)
    expect(dias[2]).toHaveTextContent('1 · 15 min')
    expect(dias[0]).toHaveTextContent('—')
  })

  it('muestra reuniones, solapes y barras por día (caso_08)', async () => {
    serve(() => fixture(caso08))
    renderApp(RUTA)
    const dias = within(
      await screen.findByRole('list', { name: 'Reuniones por día' }),
    ).getAllByRole('listitem')
    expect(statValue('Reuniones')).toHaveTextContent('5')
    expect(statValue('Tiempo')).toHaveTextContent('3 h 45 min')
    expect(statValue('Se pisan')).toHaveTextContent('3')
    expect(dias[3]).toHaveTextContent('4 · 2 h 45 min')
    expect(dias[4]).toHaveTextContent('1 · 1 h')
    // Sin alarmas: no hay tabla por alarma.
    expect(screen.queryByRole('table', { name: 'Alarmas de la semana' })).toBeNull()
  })

  it('navega semanas con el param semana y no pasa de la actual', async () => {
    const requests = serve((params) =>
      params.get('semana') === '2026-11-16' ? semanaPasada : fixture(caso01),
    )
    const user = userEvent.setup()
    renderApp(RUTA)
    const nav = await screen.findByRole('navigation', { name: 'Semanas' })
    await screen.findByText('Semana sin actividad')
    expect(within(nav).getByRole('button', { name: /Semana siguiente/ })).toBeDisabled()
    expect(within(nav).getByRole('button', { name: 'Esta semana' })).toBeDisabled()
    expect(nav).toHaveTextContent('En curso')

    await user.click(within(nav).getByRole('button', { name: /Semana anterior/ }))
    await waitFor(() => expect(nav).toHaveTextContent('Cerrada'))
    expect(requests.at(-1)?.get('semana')).toBe('2026-11-16')
    expect(requests.at(-1)?.has('now')).toBe(false)
    expect(within(nav).getByRole('button', { name: /Semana siguiente/ })).toBeEnabled()
    expect(within(nav).getByRole('button', { name: 'Esta semana' })).toBeEnabled()

    await user.click(within(nav).getByRole('button', { name: /Semana siguiente/ }))
    await waitFor(() => expect(nav).toHaveTextContent('En curso'))
    expect(requests.at(-1)?.get('semana')).toBe('2026-11-23')

    await user.click(within(nav).getByRole('button', { name: /Semana anterior/ }))
    await waitFor(() => expect(nav).toHaveTextContent('Cerrada'))
    await user.click(within(nav).getByRole('button', { name: 'Esta semana' }))
    await waitFor(() => expect(nav).toHaveTextContent('En curso'))
    expect(requests.at(-1)?.has('semana')).toBe(false)
  })

  it('guarda la nota: empuja el sobre, vuelve a pedir P1 y muestra el aviso (caso_12)', async () => {
    const requests = serve(() => fixture(caso12))
    const pushed = capturePush()
    const user = userEvent.setup()
    renderApp(RUTA)
    const form = await screen.findByRole('form', { name: 'Revisión de la semana' })
    // La intención de la semana anterior, justo arriba del formulario.
    const anterior = screen.getByRole('region', { name: 'Tu intención de la semana anterior' })
    expect(anterior).toHaveTextContent('Responder a la primera')
    expect(anterior.compareDocumentPosition(form) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

    const textarea = within(form).getByLabelText('Intención para la semana que viene')
    expect(textarea).toHaveValue('')
    await user.type(textarea, 'Contestar antes de 1 min')
    expect(within(form).getByText('24 / 2000')).toBeInTheDocument()
    const antes = requests.length
    await user.click(within(form).getByRole('button', { name: 'Guardar revisión' }))

    await waitFor(() => expect(pushed()).toBeDefined())
    const events = pushed()!.events
    expect(events).toHaveLength(1)
    expect(events[0]).toMatchObject({
      user_id: 'u1',
      device_id: 'web',
      type: 'revision_semanal_registrada',
      v: 1,
      payload: { semana: '2026-11-23', nota: 'Contestar antes de 1 min' },
    })
    expect(await screen.findByText('Revisión guardada.')).toBeInTheDocument()
    await waitFor(() => expect(requests.length).toBeGreaterThan(antes))
    expect(await screen.findByText('El teléfono aún no lo recibe')).toBeInTheDocument()
  })

  it('permite guardar una nota vacía y muestra el estado de semana vacía (caso_01)', async () => {
    serve(() => fixture(caso01))
    const pushed = capturePush()
    const user = userEvent.setup()
    renderApp(RUTA)
    expect(await screen.findByText('Semana sin actividad')).toBeInTheDocument()
    expect(screen.getByText('La semana anterior no tiene revisión registrada.')).toBeInTheDocument()
    expect(screen.queryByRole('table')).toBeNull()
    await user.click(screen.getByRole('button', { name: 'Guardar revisión' }))
    await waitFor(() => expect(pushed()).toBeDefined())
    expect(pushed()!.events[0]!.payload).toEqual({ semana: '2026-11-23', nota: '' })
  })

  it('no deja guardar más de 2000 caracteres', async () => {
    serve(() => fixture(caso01))
    const pushed = capturePush()
    const user = userEvent.setup()
    renderApp(RUTA)
    const form = await screen.findByRole('form', { name: 'Revisión de la semana' })
    await user.click(within(form).getByLabelText('Intención para la semana que viene'))
    await user.paste('a'.repeat(2001))
    expect(within(form).getByText('2001 / 2000')).toBeInTheDocument()
    expect(within(form).getByText('La nota pasa de 2000 caracteres')).toBeInTheDocument()
    expect(within(form).getByRole('button', { name: 'Guardar revisión' })).toBeDisabled()
    expect(pushed()).toBeUndefined()
  })

  it('muestra el rechazo del servidor al guardar', async () => {
    serve(() => fixture(caso01))
    server.use(
      http.post('*/sync/push', () =>
        HttpResponse.json({ error: 'payload: semana inválida' }, { status: 400 }),
      ),
    )
    const user = userEvent.setup()
    renderApp(RUTA)
    await user.click(await screen.findByRole('button', { name: 'Guardar revisión' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('payload: semana inválida')
  })

  it('muestra el error de carga con reintento', async () => {
    server.use(http.get(URL_P1, () => new HttpResponse(null, { status: 500 })))
    renderApp(RUTA)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('No se pudo cargar')
    expect(alert).toHaveTextContent('la API respondió 500')
    expect(within(alert).getByRole('button')).toBeInTheDocument()
  })

  it('aparece en la navegación principal', async () => {
    serve(() => fixture(caso01))
    renderApp(RUTA)
    const nav = screen.getByRole('navigation', { name: 'Principal' })
    expect(within(nav).getByRole('link', { name: 'Semanal' })).toHaveAttribute(
      'href',
      '/revision_semanal/semana',
    )
    expect(await screen.findByRole('heading', { name: 'Revisión semanal' })).toBeInTheDocument()
  })
})
