import { syncHandlers } from '../core/mocks'
import { alarmasHandlers } from '../features/alarmas/mocks'
import { calendarioGoogleHandlers } from '../features/calendario_google/mocks'
import { revisionSemanalHandlers } from '../features/revision_semanal/mocks'

export const handlers = [
  ...syncHandlers,
  ...alarmasHandlers,
  ...calendarioGoogleHandlers,
  ...revisionSemanalHandlers,
]
