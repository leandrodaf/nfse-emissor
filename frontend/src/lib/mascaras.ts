// Máscaras de digitação. Só arrumam o texto enquanto ela digita (pontos,
// barras, vírgula); quem interpreta e valida é sempre o backend, que recebe o
// texto como está e lê em centavos inteiros (nunca ponto flutuante).

const soDigitos = (v: string) => v.replace(/\D/g, '')

// Agrupa a parte inteira de mil em mil: 1234567 → 1.234.567.
function milhar(digitos: string): string {
  return digitos.replace(/\B(?=(\d{3})+(?!\d))/g, '.')
}

// Dinheiro no modelo "caixa eletrônico" (o dos grandes sites brasileiros):
// cada dígito digitado entra pela direita, nos centavos. Digitar 5 → "0,05",
// depois 0 → "0,50", depois 0 → "5,00"; 8500 → "85,00". Apagar tira o último
// dígito ("85,00" → "8,50"). A vírgula fica sempre nos centavos e o milhar
// aparece sozinho ("1.234,56").
//
// Colar é diferente de digitar ('anterior' é o que estava no campo): um valor
// colado com vírgula ou ponto é lido pelas mesmas regras do backend ("85.5" →
// "85,50", "1.200" → "1.200,00", "1,234.56" → "1.234,56"); colado só com
// números é em reais ("85" → "85,00").
export function mascaraDinheiro(v: string, anterior?: string): string {
  // Colar (mudança de mais de um caractere), exceto digitar um dígito por cima
  // de tudo selecionado, que recomeça do jeito caixa eletrônico.
  if (anterior !== undefined && !umaTecla(v, anterior) && v.length > 1) return lerColado(v)
  const digitos = soDigitos(v).replace(/^0+/, '')
  if (!digitos) return ''
  return formatarCentavos(digitos)
}

// Formata uma sequência de dígitos (centavos) como "1.234,56".
function formatarCentavos(digitos: string): string {
  const d = digitos.padStart(3, '0')
  const inteiro = d.slice(0, -2).replace(/^0+(?=\d)/, '')
  return `${milhar(inteiro)},${d.slice(-2)}`
}

// Uma tecla insere ou apaga no máximo um caractere num lugar só.
function umaTecla(v: string, anterior: string): boolean {
  let pos = 0
  while (pos < v.length && pos < anterior.length && v[pos] === anterior[pos]) pos++
  let fim = 0
  while (fim < v.length - pos && fim < anterior.length - pos && v[v.length - 1 - fim] === anterior[anterior.length - 1 - fim]) fim++
  return v.length - pos - fim <= 1 && anterior.length - pos - fim <= 1
}

// Valor colado: mesmas regras do backend para ponto e vírgula.
function lerColado(v: string): string {
  let t = v.replace(/[^\d,.]/g, '')
  if (!t) return ''
  if (t.includes(',') && t.lastIndexOf('.') > t.lastIndexOf(',')) {
    t = t.replace(/,/g, '').replace(/\.(\d*)$/, ',$1') // 1,234.56
  } else if (!t.includes(',')) {
    const m = t.match(/^(.*)\.(\d{1,2})$/)
    t = m ? `${m[1]},${m[2]}` : t
  }
  const [inteiroBruto, ...resto] = t.split(',')
  const inteiro = soDigitos(inteiroBruto).replace(/^0+(?=\d)/, '') || '0'
  const decimais = soDigitos(resto.join(''))
  // Mais de 2 casas: não adivinha (o backend recusa com mensagem clara).
  if (decimais.length > 2) return `${milhar(inteiro)},${decimais}`
  return formatarCentavos(inteiro + decimais.padEnd(2, '0'))
}

// Completa as casas decimais ao sair do campo (valores vindos de fora, como
// "85" ou "85,5"); o que já está no formato fica como está.
export function completarDinheiro(v: string): string {
  if (!v.trim()) return ''
  if (/^\d{1,3}(\.\d{3})*,\d{2}$/.test(v)) return v
  return lerColado(v)
}

// Percentual com duas casas, no mesmo modelo do dinheiro (600 → "6,00").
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

// Mês mm/aaaa (competência, vigência).
export function mascaraMesAno(v: string): string {
  const d = soDigitos(v).slice(0, 6)
  if (d.length <= 2) return d
  return `${d.slice(0, 2)}/${d.slice(2)}`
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
