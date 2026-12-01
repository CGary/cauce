import { useState } from 'react'
import { Button, Field, inputClass } from '../../../core/ui'
import { formatDateTime } from '../../../core/time'
import { largoNota, MAX_NOTA } from '../events'
import type { Nota } from '../types'

/**
 * Nota de la semana: precargada con la ya registrada. Guardar otra vez reemplaza; vacía vale
 * como «revisada sin intención».
 */
export function NotaForm({
  nota,
  pending,
  disabled,
  onSubmit,
}: {
  nota: Nota | null
  pending: boolean
  disabled: boolean
  onSubmit: (texto: string) => void
}) {
  const [texto, setTexto] = useState(nota?.texto ?? '')
  const largo = largoNota(texto)
  const excede = largo > MAX_NOTA
  return (
    <form
      aria-label="Revisión de la semana"
      className="flex flex-col gap-3"
      onSubmit={(event) => {
        event.preventDefault()
        if (!excede) onSubmit(texto)
      }}
    >
      <Field
        label="Intención para la semana que viene"
        hint={
          nota
            ? `Revisada el ${formatDateTime(nota.registrada_at)}. Guardar otra vez la reemplaza.`
            : 'Podés dejarla vacía: igual queda registrada la revisión.'
        }
        error={excede ? `La nota pasa de ${MAX_NOTA} caracteres` : null}
      >
        {(control) => (
          <textarea
            {...control}
            rows={4}
            className={`${inputClass} resize-y`}
            value={texto}
            onChange={(e) => setTexto(e.target.value)}
          />
        )}
      </Field>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span
          aria-live="polite"
          className={`text-caption tabular-nums ${excede ? 'font-semibold text-danger-ink' : 'text-muted'}`}
        >
          {largo} / {MAX_NOTA}
        </span>
        <Button type="submit" variant="primary" pending={pending} disabled={disabled || excede}>
          Guardar revisión
        </Button>
      </div>
    </form>
  )
}
