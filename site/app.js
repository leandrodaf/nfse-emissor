// Notefy · página de apresentação. Sem JS a página funciona; aqui só tem o que dá vida.
(() => {
  const REPO = 'leandrodaf/nfse-emissor'
  const calmo = matchMedia('(prefers-reduced-motion: reduce)').matches
  const $ = (s, el = document) => el.querySelector(s)
  const $$ = (s, el = document) => [...el.querySelectorAll(s)]
  const espera = (ms) => new Promise((ok) => setTimeout(ok, calmo ? 0 : ms))
  const quandoVisivel = (el, fn, threshold = 0.35) => {
    if (!el) return
    const o = new IntersectionObserver((es) => es.forEach((e) => { if (e.isIntersecting) { fn(e.target); o.unobserve(e.target) } }), { threshold })
    o.observe(el)
  }
  const real = (v) => v.toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })

  const topo = $('#topo')
  addEventListener('scroll', () => topo.classList.toggle('rolou', scrollY > 8), { passive: true })

  // ---------- Botão de baixar que conhece o seu sistema ----------
  const ua = navigator.userAgent
  const so = /Windows/i.test(ua) ? 'windows' : /Macintosh|Mac OS X/i.test(ua) ? 'mac' : /Linux|X11/i.test(ua) && !/Android/i.test(ua) ? 'linux' : ''
  const nomeSO = { windows: 'Windows', mac: 'Mac', linux: 'Linux' }
  const links = {
    windows: `https://github.com/${REPO}/releases/latest/download/Notefy-instalador-windows.exe`,
    mac: `https://github.com/${REPO}/releases/latest/download/Notefy-macos.dmg`,
    linux: `https://github.com/${REPO}/releases/latest`,
  }
  if (so) {
    $$('[data-rotulo-baixar]').forEach((el) => (el.textContent = `Baixar para ${nomeSO[so]}, grátis`))
    $$('a.botao-grande[data-baixar]').forEach((a) => { if (!a.getAttribute('href').startsWith('#')) a.href = links[so] })
    $(`.sistema[data-so="${so}"]`)?.classList.add('seu')
  }
  fetch(`https://api.github.com/repos/${REPO}/releases/latest`, { headers: { Accept: 'application/vnd.github+json' } })
    .then((r) => (r.ok ? r.json() : Promise.reject(r.status)))
    .then((v) => {
      const deb = (v.assets || []).find((a) => a.name.endsWith('_amd64.deb'))
      if (deb) {
        links.linux = deb.browser_download_url
        $('.sistema[data-so="linux"]')?.setAttribute('href', deb.browser_download_url)
        if (so === 'linux') $$('a.botao-grande[data-baixar]').forEach((a) => { if (!a.getAttribute('href').startsWith('#')) a.href = deb.browser_download_url })
      }
      const data = new Date(v.published_at).toLocaleDateString('pt-BR', { day: 'numeric', month: 'long', year: 'numeric' })
      const vc = $('[data-versao-curta]'); if (vc) vc.textContent = `Versão ${v.tag_name.replace(/^v/, '')} · Windows, Mac e Linux`
      const vf = $('[data-versao-final]'); if (vf) vf.innerHTML = `Versão ${v.tag_name.replace(/^v/, '')}, de ${data}. Os arquivos vêm direto do GitHub, sem cadastro e sem e-mail. No Linux: <code>sudo apt install ./notefy_*.deb</code>`
    })
    .catch(() => {})

  // ---------- Demonstração: um Notefy de mentirinha no navegador ----------
  const demo = $('[data-demo]')
  if (demo) {
    const corpo = $('[data-demo-linhas]', demo)
    const vazio = $('[data-demo-vazio]', demo)
    const acao = $('[data-demo-acao]', demo)
    const resumo = $('[data-demo-resumo]', demo)
    const estado = $('[data-demo-estado]', demo)
    const anota = $('[data-demo-anota]')
    const notas = [
      { nome: 'Mariana Costa', doc: '754.323.194-89', valor: 85 },
      { nome: 'João Pereira', doc: '199.351.819-36', valor: 120 },
      { nome: 'Patrícia Gomes', doc: '093.786.579-66', valor: 95 },
      { nome: 'Lucas Fernandes', doc: '875.749.118-60', valor: 1200, pergunta: 'R$ 1.200,00 é bem acima do normal deste cliente. É isso mesmo?' },
      { nome: 'Renata Cardoso', doc: '625.276.018-80', valor: 150 },
      { nome: 'Cliente de balcão', doc: '', valor: 85, aviso: 'sem CPF' },
    ]
    let fase = 'vazio'
    let inicio = 0
    const sit = (i, html) => { const s = $(`[data-sit="${i}"]`, corpo); if (s) s.innerHTML = html }
    const atualizar = () => {
      const total = notas.reduce((t, n) => t + n.valor, 0)
      if (fase === 'colado') resumo.textContent = `${notas.length} notas · ${real(total)}`
    }
    async function colar() {
      if (fase !== 'vazio') return
      fase = 'colando'
      inicio = performance.now()
      vazio.remove()
      estado.textContent = 'colando'; estado.className = 'demo-estado vivo'
      for (const [i, n] of notas.entries()) {
        const l = document.createElement('div')
        l.className = 'demo-linha entra'; l.setAttribute('role', 'row'); l.dataset.linha = i
        l.innerHTML = `<span role="cell"></span><span role="cell" class="doc"></span><span role="cell" class="valor"></span><span role="cell" class="sit" data-sit="${i}"><span class="p p-rasc">rascunho</span></span>`
        l.children[0].textContent = n.nome
        l.children[1].textContent = n.doc || '—'
        l.children[2].textContent = real(n.valor)
        corpo.append(l)
        await espera(170)
      }
      fase = 'colado'; atualizar()
      estado.textContent = 'rascunho'; estado.className = 'demo-estado'
      acao.disabled = false; acao.textContent = 'Conferir as notas'
    }
    async function conferir() {
      fase = 'conferindo'; acao.disabled = true
      estado.textContent = 'conferindo'; estado.className = 'demo-estado vivo'
      let pendentes = 0
      for (const [i, n] of notas.entries()) {
        await espera(140)
        if (n.pergunta) {
          pendentes++
          const linha = $(`[data-linha="${i}"]`, corpo)
          linha.classList.add('atencao')
          sit(i, `<span class="p p-aviso">pergunta</span><button type="button" data-confirmar="${i}">É isso</button>`)
          const q = document.createElement('span'); q.className = 'demo-pergunta'; q.textContent = n.pergunta; linha.append(q)
        } else if (n.aviso) {
          sit(i, `<span class="p p-ok">pronta</span><span class="p p-aviso">${n.aviso}</span>`)
        } else sit(i, '<span class="p p-ok">pronta</span>')
      }
      fase = 'conferido'
      estado.textContent = 'revisão'; estado.className = 'demo-estado'
      resumo.textContent = pendentes ? 'Falta 1 resposta antes de emitir' : `${notas.length} prontas`
      acao.textContent = `Emitir ${notas.length} notas`
      acao.disabled = pendentes > 0
    }
    corpo.addEventListener('click', (e) => {
      const b = e.target.closest('[data-confirmar]')
      if (!b) return
      const i = b.dataset.confirmar
      const linha = $(`[data-linha="${i}"]`, corpo)
      linha.classList.remove('atencao'); $('.demo-pergunta', linha)?.remove()
      sit(i, '<span class="p p-ok">pronta</span>')
      resumo.textContent = `${notas.length} prontas · ${real(notas.reduce((t, n) => t + n.valor, 0))}`
      acao.disabled = false
      acao.classList.add('verde')
    })
    async function emitir() {
      fase = 'emitindo'; acao.disabled = true; acao.classList.remove('verde')
      estado.textContent = 'emitindo'; estado.className = 'demo-estado vivo'
      let feitas = 0
      for (const [i] of notas.entries()) {
        sit(i, '<span class="p p-envio">enviando</span>')
        resumo.textContent = `Emitindo… ${feitas} de ${notas.length}`
        await espera(420)
        if (i === 3) {
          const aviso = document.createElement('div')
          aviso.className = 'demo-aviso-rede'; aviso.textContent = 'A internet caiu. O Notefy está esperando para continuar sozinho…'
          $(`[data-linha="${i}"]`, corpo).after(aviso)
          await espera(1500)
          aviso.textContent = 'Voltou. Conferindo com o governo antes de reenviar: a nota não tinha ido. Enviando agora.'
          await espera(1100)
          aviso.remove()
        }
        feitas++
        sit(i, `<span class="p p-ok">emitida · nº ${14 + i}</span><span class="chave">3513801…${String(482 + i * 37).padStart(4, '0')}</span>`)
      }
      const s = Math.max(1, Math.round((performance.now() - inicio) / 1000))
      fase = 'fim'
      estado.textContent = 'pronto'; estado.className = 'demo-estado feito'
      resumo.textContent = `${notas.length} emitidas · nenhuma duplicada`
      acao.textContent = 'Recomeçar'; acao.disabled = false
      anota.innerHTML = `pronto. ${s} segundos, e a internet ainda caiu no meio.<br>agora faz isso com os seus clientes → <a href="#baixar">baixar</a>`
      anota.classList.add('mostra')
    }
    function recomecar() {
      corpo.innerHTML = ''
      $('.demo-tabela', demo).append(vazio)
      fase = 'vazio'; acao.disabled = true; acao.textContent = 'Conferir'; resumo.textContent = '0 notas'
      estado.textContent = 'rascunho'; estado.className = 'demo-estado'
      anota.classList.remove('mostra')
    }
    $('[data-demo-colar]', demo).addEventListener('click', colar)
    acao.addEventListener('click', () => {
      if (fase === 'colado') conferir()
      else if (fase === 'conferido') emitir()
      else if (fase === 'fim') recomecar()
    })
    // Ctrl+V com a demonstração à vista cola a planilha de exemplo.
    addEventListener('keydown', (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'v' && fase === 'vazio') {
        const r = demo.getBoundingClientRect()
        if (r.top < innerHeight && r.bottom > 0 && !/input|textarea/i.test(document.activeElement?.tagName)) { e.preventDefault(); colar() }
      }
    })
    $('[data-ir-demo]')?.addEventListener('click', () => {
      demo.scrollIntoView({ behavior: calmo ? 'auto' : 'smooth', block: 'center' })
      $('[data-demo-colar]', demo)?.focus({ preventScroll: true })
    })
  }

  // ---------- Conversa com a IA ----------
  const ia = $('[data-ia]')
  if (ia) quandoVisivel(ia, async () => {
    for (const li of $$('[data-rastro] li', ia)) { await espera(650); li.classList.add('feito') }
    await espera(350)
    $('[data-confirma]', ia).classList.add('mostra')
  }, 0.45)

  // ---------- Trilho de telas: arrastar com o mouse e setas ----------
  const trilho = $('[data-trilho]')
  if (trilho) {
    let x0 = 0, s0 = 0, arrastando = false
    trilho.addEventListener('pointerdown', (e) => { if (e.pointerType !== 'mouse') return; arrastando = true; x0 = e.clientX; s0 = trilho.scrollLeft; trilho.classList.add('arrastando'); trilho.setPointerCapture(e.pointerId) })
    trilho.addEventListener('pointermove', (e) => { if (arrastando) trilho.scrollLeft = s0 - (e.clientX - x0) })
    const soltar = () => { arrastando = false; trilho.classList.remove('arrastando') }
    trilho.addEventListener('pointerup', soltar); trilho.addEventListener('pointercancel', soltar)
    const passo = () => trilho.querySelector('figure').getBoundingClientRect().width + 22
    $('[data-trilho-prox]')?.addEventListener('click', () => trilho.scrollBy({ left: passo(), behavior: 'smooth' }))
    $('[data-trilho-ant]')?.addEventListener('click', () => trilho.scrollBy({ left: -passo(), behavior: 'smooth' }))
  }

  // ---------- Calculadora de honorários ----------
  const calc = $('[data-calc]')
  if (calc) {
    const nn = (n) => `${n} ${n === 1 ? 'nota' : 'notas'}`
    const conta = () => {
      const n = Number(calc.value), f1 = Math.min(n, 30), f2 = Math.max(n - 30, 0)
      $('[data-calc-n]').textContent = n
      $('[data-calc-r1]').textContent = `${nn(f1)} × R$ 6`
      $('[data-calc-f1]').textContent = real(f1 * 6)
      $('[data-calc-r2]').textContent = `${nn(f2)} × R$ 4`
      $('[data-calc-f2]').textContent = real(f2 * 4)
      $('[data-calc-total]').textContent = real(f1 * 6 + f2 * 4 + 150)
    }
    calc.addEventListener('input', conta); conta()
  }

  // ---------- Aparição suave ----------
  if (!calmo) $$('.promessa, .vantagens li, .calculadora, .quem-grade > div, .faq details, .como-comecar li, .sistema').forEach((el, i) => {
    el.classList.add('aparece'); el.style.transitionDelay = `${(i % 3) * 80}ms`
    quandoVisivel(el, (x) => x.classList.add('visto'), 0.15)
  })
})()
