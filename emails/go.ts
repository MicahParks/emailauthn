export const action = (expr: string) => `{{ ${expr} }}`

export const v = (field: string) => action(`html .${field}`)
