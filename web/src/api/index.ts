import type { Api } from './types'
import { createHttpApi } from './client'

export * from './types'
export { ApiError, isUnreachable, errorMessage } from './client'

export const MOCK = import.meta.env.VITE_MOCK === '1'

// Mock fixtures are only pulled in (and bundled) in mock mode.
const impl: Promise<Api> = MOCK
  ? import('./mock').then((m) => m.createMockApi())
  : Promise.resolve(createHttpApi())

type Methods<T> = { [K in keyof T]: T[K] extends (...a: infer A) => infer R ? (...a: A) => R : never }

function lazy(p: Promise<Api>): Api {
  return new Proxy({} as Api, {
    get(_t, key: string) {
      return (...args: unknown[]) =>
        p.then((a) => (a[key as keyof Api] as (...x: unknown[]) => Promise<unknown>)(...args))
    },
  }) as Methods<Api>
}

export const api: Api = lazy(impl)
