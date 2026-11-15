// Lê um arquivo escolhido ou arrastado como data URL (base64) para mandar ao Go.
// Quem valida o conteúdo é o backend.
export function lerComoDataURL(arquivo: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const leitor = new FileReader()
    leitor.onload = () => resolve(String(leitor.result))
    leitor.onerror = () => reject(leitor.error ?? new Error('não foi possível ler o arquivo'))
    leitor.readAsDataURL(arquivo)
  })
}
