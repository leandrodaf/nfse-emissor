import { Download, Minus, Plus } from 'lucide-react'
import { GlobalWorkerOptions, getDocument, type PDFDocumentLoadingTask, type PDFDocumentProxy } from 'pdfjs-dist'
import workerUrl from 'pdfjs-dist/build/pdf.worker.min.mjs?url'
import { useEffect, useRef, useState } from 'react'

import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import type { aplicacao } from '@/lib/backend'

GlobalWorkerOptions.workerSrc = workerUrl

// Mostra um PDF dentro do app. O WebKit do Linux não abre PDF sozinho, então
// as páginas são desenhadas com o pdf.js (igual em Linux, macOS e Windows).
export function VisualizadorPDF({
  titulo,
  carregar,
  aoSalvar,
  fechar,
}: {
  titulo: string
  carregar: () => Promise<aplicacao.ArquivoParaVer>
  aoSalvar?: () => void
  fechar: () => void
}) {
  const [doc, setDoc] = useState<PDFDocumentProxy | null>(null)
  const [erro, setErro] = useState('')
  const [zoom, setZoom] = useState(1.2)

  useEffect(() => {
    let vivo = true
    let tarefa: PDFDocumentLoadingTask | null = null
    carregar()
      .then(async (a) => {
        if (!a.ok) throw new Error(a.erro || 'não deu para abrir o PDF')
        const bytes = Uint8Array.from(atob(a.base64), (c) => c.charCodeAt(0))
        tarefa = getDocument({ data: bytes })
        const aberto = await tarefa.promise
        if (vivo) setDoc(aberto)
      })
      .catch((e) => vivo && setErro(String(e.message ?? e)))
    return () => {
      vivo = false
      void (tarefa as PDFDocumentLoadingTask | null)?.destroy()
    }
  }, [carregar])

  return (
    <Dialog open onOpenChange={(a) => !a && fechar()}>
      <DialogContent className="flex max-h-[92vh] flex-col sm:max-w-4xl">
        <DialogHeader>
          <DialogTitle>{titulo}</DialogTitle>
          <DialogDescription className="flex items-center gap-2">
            <Button size="icon" variant="outline" aria-label="Diminuir" onClick={() => setZoom((z) => Math.max(0.6, z - 0.2))}>
              <Minus />
            </Button>
            <span className="w-12 text-center tabular-nums">{Math.round(zoom * 100)}%</span>
            <Button size="icon" variant="outline" aria-label="Aumentar" onClick={() => setZoom((z) => Math.min(3, z + 0.2))}>
              <Plus />
            </Button>
            {aoSalvar && (
              <Button size="sm" variant="outline" className="ml-auto" onClick={aoSalvar}>
                <Download /> Salvar PDF
              </Button>
            )}
          </DialogDescription>
        </DialogHeader>
        <div className="bg-muted/50 min-h-0 flex-1 overflow-auto rounded-md p-3">
          {erro && <p className="text-destructive text-sm">{erro}</p>}
          {!erro && !doc && <Skeleton className="mx-auto h-[70vh] w-full max-w-2xl" />}
          {doc && Array.from({ length: doc.numPages }, (_, i) => <Pagina key={i} doc={doc} numero={i + 1} zoom={zoom} />)}
        </div>
      </DialogContent>
    </Dialog>
  )
}

function Pagina({ doc, numero, zoom }: { doc: PDFDocumentProxy; numero: number; zoom: number }) {
  const canvas = useRef<HTMLCanvasElement>(null)

  useEffect(() => {
    let tarefa: { cancel: () => void } | null = null
    let vivo = true
    void doc.getPage(numero).then((pagina) => {
      const c = canvas.current
      if (!vivo || !c) return
      const escala = zoom * (window.devicePixelRatio || 1)
      const vp = pagina.getViewport({ scale: escala })
      c.width = vp.width
      c.height = vp.height
      c.style.width = `${vp.width / (window.devicePixelRatio || 1)}px`
      const r = pagina.render({ canvas: c, viewport: vp })
      tarefa = r
      r.promise.catch(() => {})
    })
    return () => {
      vivo = false
      tarefa?.cancel()
    }
  }, [doc, numero, zoom])

  return <canvas ref={canvas} className="mx-auto mb-3 block bg-white shadow" />
}
