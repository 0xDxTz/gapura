import { getContext, setContext } from 'svelte'

export interface FieldContext {
  id: string
  readonly describedby: string | undefined
  readonly invalid: boolean
}

const KEY = Symbol('field')
export const provideField = (field: FieldContext) => setContext(KEY, field)

/** The attributes that tie an input to the <Field> around it. */
export function fieldAttrs() {
  const field = getContext<FieldContext | undefined>(KEY)
  return () => ({
    id: field?.id,
    'aria-describedby': field?.describedby,
    'aria-invalid': field?.invalid || undefined,
  })
}
