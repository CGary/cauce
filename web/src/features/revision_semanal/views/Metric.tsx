/**
 * Cifra con etiqueta y comparación, como `Stat` de core pero para grillas: ocupa su celda y el
 * valor nunca se parte en dos líneas («2 h 45 min»). Orden de spans: etiqueta, valor, ayuda.
 */
export function Metric({
  label,
  value,
  hint,
}: {
  label: string
  value: string | number
  hint?: string
}) {
  return (
    <div className="flex h-full flex-col gap-0.5 rounded-control bg-primary-soft px-3 py-3 text-primary-ink sm:px-4">
      <span className="text-caption font-medium">{label}</span>
      <span className="text-heading font-semibold whitespace-nowrap tabular-nums sm:text-title">
        {value}
      </span>
      {hint && <span className="text-caption">{hint}</span>}
    </div>
  )
}
