import { History, Lock, Send, Settings, Users, Wallet } from 'lucide-react'
import type { ReactNode } from 'react'

import icone from '@/assets/icone.png'
import { FilaStatus } from '@/components/FilaStatus'
import { RodapeBackup } from '@/components/RodapeBackup'
import type { Navegar, Tela } from '@/lib/navegacao'
import { usePessoa, usePode } from '@/lib/pessoa'
import { cn } from '@/lib/utils'

type Props = {
  tela: Tela
  navegar: Navegar
  bloquear: () => void
  mac: boolean
}

// Barra lateral no estilo do Finder/Mail: translúcida no Mac (o vidro vem da
// janela), itens com ícone, o selecionado em destaque, e embaixo o que é do app.
export function BarraLateral({ tela, navegar, bloquear, mac }: Props) {
  const areaDoCliente = 'id' in tela
  const pessoa = usePessoa()
  const honorarios = usePode('honorarios')
  return (
    <aside className="bg-sidebar text-sidebar-foreground flex w-56 shrink-0 flex-col border-r border-[var(--sidebar-border)]">
      {/* Topo arrastável: no Mac fica ao lado dos botões da janela. */}
      <div className={cn('arrastavel flex h-[52px] shrink-0 items-center px-4', mac && 'pl-[84px]')}>
        <span className="flex items-center gap-2 text-[13px] font-semibold">
          <img src={icone} alt="" className="size-5" draggable={false} />
          Notefy
        </span>
      </div>
      <nav className="grid gap-0.5 px-2.5 pt-1" aria-label="Menu">
        <Secao>Emissão</Secao>
        <Item icone={<Users />} ativo={tela.nome === 'clientes' || areaDoCliente} onClick={() => navegar({ nome: 'clientes' })}>
          Clientes
        </Item>
        <Item icone={<Send />} ativo={tela.nome === 'envios'} onClick={() => navegar({ nome: 'envios' })}>
          Envios
        </Item>
        <Item icone={<History />} ativo={tela.nome === 'historico'} onClick={() => navegar({ nome: 'historico' })}>
          Histórico
        </Item>
        <Secao>Escritório</Secao>
        {honorarios && (
          <Item icone={<Wallet />} ativo={tela.nome === 'honorarios'} onClick={() => navegar({ nome: 'honorarios' })}>
            Honorários
          </Item>
        )}
        <Item icone={<Settings />} ativo={tela.nome === 'configuracoes'} onClick={() => navegar({ nome: 'configuracoes' })}>
          Configurações
        </Item>
      </nav>
      <div className="mt-auto grid gap-1 px-2.5 pb-3">
        <FilaStatus aoAbrir={() => navegar({ nome: 'envios' })} />
        <RodapeBackup aoAbrir={() => navegar({ nome: 'configuracoes' })} />
        {pessoa && (
          <div className="text-muted-foreground truncate px-2 pt-1 text-[11px]" title={`${pessoa.nome} · ${pessoa.papelRotulo}`}>
            {pessoa.nome} · {pessoa.papelRotulo}
          </div>
        )}
        <Item icone={<Lock />} ativo={false} onClick={bloquear}>
          Bloquear
        </Item>
      </div>
    </aside>
  )
}

function Secao({ children }: { children: ReactNode }) {
  return <div className="text-muted-foreground px-2 pt-3 pb-1 text-[11px] font-semibold">{children}</div>
}

function Item({ icone, ativo, onClick, children }: { icone: ReactNode; ativo: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      onClick={onClick}
      aria-current={ativo ? 'page' : undefined}
      className={cn(
        'flex h-7 items-center gap-2 rounded-md px-2 text-left text-[13px] transition-colors duration-100 [&_svg]:size-4 [&_svg]:shrink-0',
        ativo ? 'bg-sidebar-accent text-sidebar-accent-foreground font-medium [&_svg]:text-primary' : 'hover:bg-sidebar-accent/60 [&_svg]:text-primary/85',
      )}
    >
      {icone}
      {children}
    </button>
  )
}
