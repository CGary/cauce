import { lazy } from 'react'
import type { FeatureModule } from '../../core/feature'

export const revisionSemanal: FeatureModule = {
  id: 'revision_semanal',
  title: 'Revisión',
  routes: [
    {
      path: 'semana',
      title: 'Semanal',
      Component: lazy(() => import('./views/RevisionSemanalView')),
    },
  ],
}
