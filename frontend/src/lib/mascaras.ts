// Máscaras de digitação. Só arrumam o texto enquanto ela digita (pontos,
// barras, vírgula); quem interpreta e valida é sempre o backend, que recebe o
// texto como está e lê em centavos inteiros (nunca ponto flutuante).

const soDigitos = (v: string) => v.replace(/\D/g, '')

// Agrupa a parte inteira de mil em mil: 1234567 → 1.234.567.
function milhar(digitos: string): string {
  return digitos.replace(/\B(?=(\d{3})+(?!\d))/g, '.')
}

// Dinheiro: "1234,5" → "1.234,5"; ao sair do campo, completarDinheiro põe as
// duas casas ("85" → "85,00").
//
// 'anterior' é o texto que estava no campo. Quando a mudança é uma tecla
// (digitar ou apagar um caractere), os pontos no campo são os de milhar que a
// própria máscara pôs: são tirados e refeitos, e um ponto digitado vira
// vírgula (teclado numérico). Só quando o texto é colado valem as regras do
// backend para ler o ponto: seguido de 1 ou 2 dígitos no fim é decimal
// ("85.50"), seguido de 3 é milhar ("1.200"), e "1,234.56" (americano) vira
// "1.234,56". Nunca descarta dígito em silêncio: com mais de 2 casas o texto
// fica como está e o backend recusa com mensagem clara.
export function mascaraDinheiro(v: string, anterior?: string): string {
  let t = v.replace(/[^\d,.]/g, '')
  // Uma tecla insere ou apaga no máximo um caractere num lugar só: o resto do
  // texto (começo e fim) fica igual. Colar por cima muda mais que isso.
  let pos = 0
  let tecla = false
  if (anterior !== undefined) {
    while (pos < v.length && pos < anterior.length && v[pos] === anterior[pos]) pos++
    let fim = 0
    while (fim < v.length - pos && fim < anterior.length - pos && v[v.length - 1 - fim] === anterior[anterior.length - 1 - fim]) fim++
    tecla = v.length - pos - fim <= 1 && anterior.length - pos - fim <= 1
  }
  if (tecla && anterior !== undefined) {
    const digitouPonto = v.length === anterior.length + 1 && v[pos] === '.'
    let s = v
    if (digitouPonto) s = anterior.includes(',') ? v.slice(0, pos) + v.slice(pos + 1) : v.slice(0, pos) + ',' + v.slice(pos + 1)
    t = s.replace(/[^\d,]/g, '')
  } else if (t.includes(',') && t.lastIndexOf('.') > t.lastIndexOf(',')) {
    t = t.replace(/,/g, '').replace(/\.(\d*)$/, ',$1') // 1,234.56
  } else if (!t.includes(',')) {
    if (t.endsWith('.')) t = t.slice(0, -1) + ','
    else {
      const m = t.match(/^(.*)\.(\d{1,2})$/)
      if (m) t = `${m[1]},${m[2]}`
    }
  }
  const [inteiroBruto, ...resto] = t.split(',')
  const inteiro = soDigitos(inteiroBruto).replace(/^0+(?=\d)/, '')
  if (resto.length === 0) return milhar(inteiro)
  const decimais = soDigitos(resto.join(''))
  return `${milhar(inteiro || '0')},${decimais}`
}

// Completa as casas decimais ao sair do campo: "85" → "85,00", "85,5" → "85,50".
export function completarDinheiro(v: string): string {
  if (!v.trim()) return ''
  const m = mascaraDinheiro(v)
  const [inteiro, dec = ''] = m.split(',')
  if (dec.length > 2) return m // mais de 2 casas: o backend recusa com a mensagem certa
  return `${inteiro || '0'},${dec.padEnd(2, '0')}`
}

// Percentual com duas casas ("6,00"), sem separador de milhar.
export function mascaraPercentual(v: string, anterior?: string): string {
  return mascaraDinheiro(v, anterior).replace(/\./g, '')
}

// CPF (11 dígitos) ou CNPJ (14 caracteres; o CNPJ novo pode ter letras nas 12 primeiras posições).
export function mascaraDocumento(v: string): string {
  const t = v.toUpperCase().replace(/[^0-9A-Z]/g, '').slice(0, 14)
  if (t.length <= 11 && /^\d*$/.test(t)) return mascaraCPF(t)
  return mascaraCNPJ(t)
}

export function mascaraCPF(v: string): string {
  const d = soDigitos(v).slice(0, 11)
  return d
    .replace(/^(\d{3})(\d)/, '$1.$2')
    .replace(/^(\d{3})\.(\d{3})(\d)/, '$1.$2.$3')
    .replace(/\.(\d{3})(\d{1,2})$/, '.$1-$2')
}

export function mascaraCNPJ(v: string): string {
  const t = v.toUpperCase().replace(/[^0-9A-Z]/g, '').slice(0, 14)
  let s = t.slice(0, 2)
  if (t.length > 2) s += '.' + t.slice(2, 5)
  if (t.length > 5) s += '.' + t.slice(5, 8)
  if (t.length > 8) s += '/' + t.slice(8, 12)
  if (t.length > 12) s += '-' + t.slice(12, 14)
  return s
}

// Data dd/mm/aaaa.
export function mascaraData(v: string): string {
  const d = soDigitos(v).slice(0, 8)
  if (d.length <= 2) return d
  if (d.length <= 4) return `${d.slice(0, 2)}/${d.slice(2)}`
  return `${d.slice(0, 2)}/${d.slice(2, 4)}/${d.slice(4)}`
}

// Telefone (00) 0000-0000 ou (00) 00000-0000.
export function mascaraTelefone(v: string): string {
  const d = soDigitos(v).slice(0, 11)
  if (d.length === 0) return ''
  if (d.length <= 2) return `(${d}`
  const ddd = d.slice(0, 2)
  const n = d.slice(2)
  if (n.length <= 4) return `(${ddd}) ${n}`
  const corte = n.length === 9 ? 5 : 4
  return `(${ddd}) ${n.slice(0, corte)}-${n.slice(corte)}`
}

// Só números, com limite de tamanho (código IBGE, série, número, porta…).
export const soNumeros = (max: number) => (v: string) => soDigitos(v).slice(0, max)
