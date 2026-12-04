export { cn } from "cn"

// Texto com plural ("1 nota", "3 notas"). Só formatação: nenhuma regra aqui.
export function plural(n: number, um: string, varios: string): string {
  return `${n} ${n === 1 ? um : varios}`
}
