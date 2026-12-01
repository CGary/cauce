import type { FeatureModule } from '../core/feature'
import { alarmas } from './alarmas'
import { calendarioGoogle } from './calendario_google'
import { revisionSemanal } from './revision_semanal'

/** Registro explícito, en el orden de la navegación (igual que en Android). */
export const FEATURES: FeatureModule[] = [alarmas, calendarioGoogle, revisionSemanal]
