import { formatDiaLargo } from '../format'
import type { NotaAnterior as NotaAnteriorData } from '../types'

/** La intención escrita la semana anterior, para compararla antes de escribir la nueva. */
export function NotaAnterior({ nota }: { nota: NotaAnteriorData | null }) {
  return (
    <section aria-labelledby="nota-anterior" className="flex flex-col gap-1">
      <h3 id="nota-anterior" className="text-caption font-semibold text-muted">
        Tu intención de la semana anterior
      </h3>
      {nota === null ? (
        <p className="text-muted">La semana anterior no tiene revisión registrada.</p>
      ) : nota.texto === '' ? (
        <p className="text-muted">
          La revisaste (semana del {formatDiaLargo(nota.semana)}) sin escribir intención.
        </p>
      ) : (
        <blockquote className="whitespace-pre-wrap border-l-4 border-primary bg-surface-2 px-4 py-3 rounded-control">
          {nota.texto}
        </blockquote>
      )}
    </section>
  )
}
