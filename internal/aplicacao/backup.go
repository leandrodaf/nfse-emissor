package aplicacao

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/backup"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/cofre"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/google"
	"github.com/leandrodaf/nfse-emissor/internal/nfselida"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

const (
	cfgBackupChave  = "backup.chave" // chave derivada da senha de backup, cifrada pelo cofre
	ctxBackupChave  = "config:backup:chave"
	cfgBackupPasta  = "backup.pasta"
	cfgBackupUltimo = "backup.ultimo"
	cfgBackupErro   = "backup.erro"
	cfgBackupTeste  = "backup.teste"
	cfgReconciliar  = "reconciliacao.pendente"
	// cfgSerieTrocada: "sim" depois que esta restauração deu série própria aos
	// clientes (a reconciliação pode ser repetida; a série só muda uma vez).
	cfgSerieTrocada = "reconciliacao.serie_trocada"

	backupDiario       = 24 * time.Hour
	backupAlerta       = 48 * time.Hour
	backupEsperaFalha  = 15 * time.Minute
	testeRestauracao   = 30 * 24 * time.Hour
	esperaDepoisDoLote = time.Minute
	limiteReconciliar  = 2000
)

// registroBackup é o último backup (ou a última falha) guardado no banco.
type registroBackup struct {
	Quando   time.Time `json:"quando"`
	Destino  string    `json:"destino"`
	Nome     string    `json:"nome"`
	Tamanho  int64     `json:"tamanho"`
	Mensagem string    `json:"mensagem"`
	OK       bool      `json:"ok"`
}

func (a *App) lerRegistro(ctx context.Context, chave string) (*registroBackup, error) {
	j, err := a.banco.Configuracao(ctx, chave)
	if err != nil || j == "" {
		return nil, err
	}
	var r registroBackup
	if err := json.Unmarshal([]byte(j), &r); err != nil {
		return nil, nil
	}
	return &r, nil
}

func (a *App) gravarRegistro(ctx context.Context, chave string, r registroBackup) {
	j, _ := json.Marshal(r)
	_ = a.banco.DefinirConfiguracao(ctx, chave, string(j))
}

// chaveBackup lê a chave derivada da senha de backup (nil se não configurado).
func (a *App) chaveBackup(ctx context.Context) (*backup.Chave, error) {
	s, err := a.banco.Configuracao(ctx, cfgBackupChave)
	if err != nil || s == "" {
		return nil, err
	}
	cif, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	j, err := a.cfg.Cofre.Decifrar(cif, ctxBackupChave)
	if err != nil {
		return nil, err
	}
	var ch backup.Chave
	if err := json.Unmarshal(j, &ch); err != nil {
		return nil, err
	}
	return &ch, nil
}

// destinoBackup devolve onde as cópias ficam (nil se não configurado).
func (a *App) destinoBackup(ctx context.Context) (backup.Destino, error) {
	if via, _ := a.banco.Configuracao(ctx, cfgBackupVia); via == "drive" {
		if a.google == nil || a.google.ContaAtual() == nil {
			return nil, errors.New("entre com o Google nas Configurações para o backup ir ao Drive")
		}
		return &google.Drive{G: a.google}, nil
	}
	p, err := a.banco.Configuracao(ctx, cfgBackupPasta)
	if err != nil || p == "" {
		return nil, err
	}
	return backup.Pasta{Caminho: p}, nil
}

// ---------- Configuração (tela) ----------

// CopiaLinha é uma cópia guardada.
type CopiaLinha struct {
	Nome    string `json:"nome"`
	Quando  string `json:"quando"`
	Tamanho string `json:"tamanho"`
}

// TelaBackup é a seção de backup das Configurações.
type TelaBackup struct {
	Configurado bool   `json:"configurado"`
	Pasta       string `json:"pasta"`
	// Destino: "pasta" ou "drive"; DriveConta: e-mail da conta Google ("" = não conectada).
	Destino    string       `json:"destino"`
	DriveConta string       `json:"driveConta"`
	Status     InfoBackup   `json:"status"`
	Teste      string       `json:"teste"`
	Copias     []CopiaLinha `json:"copias"`
	Aviso      string       `json:"aviso"`
}

// InfoBackup é a linha de status ("Último backup: hoje 18:02").
type InfoBackup struct {
	Configurado bool   `json:"configurado"`
	Texto       string `json:"texto"`
	Alerta      bool   `json:"alerta"`
}

// StatusBackup para o rodapé do app.
func (a *App) StatusBackup() InfoBackup {
	if a.pronto() != nil {
		return InfoBackup{}
	}
	return a.statusBackup(a.ctx)
}

func (a *App) statusBackup(ctx context.Context) InfoBackup {
	if ch, err := a.chaveBackup(ctx); err != nil || ch == nil {
		return InfoBackup{Texto: "Backup não configurado", Alerta: true}
	}
	i := InfoBackup{Configurado: true}
	ult, _ := a.lerRegistro(ctx, cfgBackupUltimo)
	erro, _ := a.lerRegistro(ctx, cfgBackupErro)
	agora := a.cfg.Agora()
	if ult == nil {
		i.Texto, i.Alerta = "Ainda sem backup", true
	} else {
		i.Texto = "Último backup: " + quandoRelativo(ult.Quando, agora)
		i.Alerta = agora.Sub(ult.Quando) > backupAlerta
	}
	if erro != nil && (ult == nil || erro.Quando.After(ult.Quando)) {
		i.Texto += " · falhou " + quandoRelativo(erro.Quando, agora) + ": " + erro.Mensagem
		i.Alerta = i.Alerta || ult == nil || agora.Sub(ult.Quando) > backupAlerta
	}
	return i
}

// Backup monta a seção de backup das Configurações.
func (a *App) Backup() (*TelaBackup, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	t := &TelaBackup{Copias: []CopiaLinha{}, Status: a.statusBackup(ctx),
		Aviso: "Guarde a senha de backup num lugar seguro (um gerenciador de senhas): sem ela ninguém abre as cópias, nem nós."}
	t.Configurado = t.Status.Configurado
	t.Pasta, _ = a.banco.Configuracao(ctx, cfgBackupPasta)
	t.Destino, _ = a.banco.Configuracao(ctx, cfgBackupVia)
	if t.Destino == "" {
		t.Destino = "pasta"
	}
	if a.google != nil {
		if c := a.google.ContaAtual(); c != nil {
			t.DriveConta = c.Email
		}
	}
	if r, _ := a.lerRegistro(ctx, cfgBackupTeste); r != nil {
		if r.OK {
			t.Teste = "Teste de restauração: ok em " + dataHora(r.Quando)
		} else {
			t.Teste = "Teste de restauração falhou em " + dataHora(r.Quando) + ": " + r.Mensagem
		}
	}
	if d, err := a.destinoBackup(ctx); err == nil && d != nil {
		if l, err := d.Listar(ctx); err == nil {
			for i := len(l) - 1; i >= 0 && len(t.Copias) < 40; i-- {
				t.Copias = append(t.Copias, CopiaLinha{Nome: l[i].Nome, Quando: dataHora(l[i].Criado), Tamanho: tamanho(l[i].Tamanho)})
			}
		}
	}
	return t, nil
}

// EscolherPastaBackup abre o seletor de pasta do sistema ("" se cancelou).
func (a *App) EscolherPastaBackup() string {
	if err := a.exigir(acesso.Configurar); err != nil {
		return ""
	}
	if a.cfg.EscolherPasta == nil {
		return ""
	}
	p, err := a.cfg.EscolherPasta("Pasta para guardar os backups")
	if err != nil {
		return ""
	}
	return p
}

// ConfigurarBackup grava a senha de backup e a pasta, e já faz a primeira cópia.
// Senha em branco mantém a atual (troca só da pasta).
// destino: "pasta" ou "drive" (Google Drive da conta conectada).
func (a *App) ConfigurarBackup(senha, confirmacao, destino, pasta string) Resultado {
	if err := a.exigir(acesso.Configurar); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	a.decisaoBackupMu.Lock()
	defer a.decisaoBackupMu.Unlock()
	ctx := a.ctx
	erros := map[string]string{}
	atual, err := a.chaveBackup(ctx)
	if err != nil {
		return falha(err)
	}
	if senha != "" || atual == nil {
		if senha != confirmacao {
			erros["confirmacao"] = "as senhas não são iguais"
		}
		if len([]rune(senha)) < backup.TamanhoMinimoSenha {
			erros["senha"] = backup.ErrSenhaCurta.Error()
		}
		if senha != "" && a.cfg.Cofre.ConferirSenha(senha) == nil {
			erros["senha"] = "use uma senha diferente da senha mestra"
		}
	}
	p := backup.Pasta{Caminho: strings.TrimSpace(pasta)}
	if destino == "drive" {
		if a.google == nil || a.google.ContaAtual() == nil {
			erros["destino"] = "entre com o Google primeiro (cartão Conta Google)"
		}
	} else if err := p.Conferir(); err != nil {
		erros["pasta"] = err.Error()
	}
	if len(erros) > 0 {
		return errosCampo(erros)
	}
	if senha != "" {
		ch, err := backup.NovaChave(senha, a.kdfBackup())
		if err != nil {
			return errosCampo(map[string]string{"senha": err.Error()})
		}
		j, _ := json.Marshal(ch)
		cif, err := a.cfg.Cofre.Cifrar(j, ctxBackupChave)
		if err != nil {
			return falha(err)
		}
		if err := a.banco.DefinirConfiguracao(ctx, cfgBackupChave, base64.StdEncoding.EncodeToString(cif)); err != nil {
			return falha(err)
		}
	}
	via := "pasta"
	if destino == "drive" {
		via = "drive"
	} else if err := a.banco.DefinirConfiguracao(ctx, cfgBackupPasta, p.Caminho); err != nil {
		return falha(err)
	}
	if err := a.banco.DefinirConfiguracao(ctx, cfgBackupVia, via); err != nil {
		return falha(err)
	}
	if d, err := a.destinoBackup(ctx); err == nil && d != nil {
		_ = a.auditar(ctx, a.nomeDeQuem(), "Backup configurado", 0, 0, d.Nome())
	}
	if err := a.fazerBackup(ctx); err != nil {
		return falha(fmt.Errorf("configurado, mas a primeira cópia falhou: %w", err))
	}
	return Resultado{OK: true}
}

// FazerBackupAgora faz uma cópia na hora.
func (a *App) FazerBackupAgora() Resultado {
	if err := a.exigir(acesso.Configurar); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if err := a.fazerBackup(a.ctx); err != nil {
		return falha(err)
	}
	return Resultado{OK: true}
}

func (a *App) kdfBackup() backup.KDF {
	if a.cfg.KDFBackup != nil {
		return *a.cfg.KDFBackup
	}
	return backup.KDFPadrao
}

// ---------- A cópia ----------

// fazerBackup copia o banco (VACUUM INTO), junta a chave do cofre, cifra e
// grava no destino. Depois aplica a retenção.
func (a *App) fazerBackup(ctx context.Context) error {
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	ch, err := a.chaveBackup(ctx)
	if err != nil || ch == nil {
		return errors.Join(errors.New("o backup não está configurado"), err)
	}
	dest, err := a.destinoBackup(ctx)
	if err != nil || dest == nil {
		return errors.Join(errors.New("escolha onde guardar os backups"), err)
	}
	falhar := func(err error) error {
		a.gravarRegistro(ctx, cfgBackupErro, registroBackup{Quando: a.cfg.Agora(), Destino: dest.Nome(), Mensagem: err.Error()})
		return err
	}
	tmp, err := os.MkdirTemp("", "nfse-backup-")
	if err != nil {
		return falhar(err)
	}
	defer os.RemoveAll(tmp)
	copia := filepath.Join(tmp, "nfse.db")
	if err := a.banco.CopiaConsistente(ctx, copia); err != nil {
		return falhar(fmt.Errorf("copiar o banco: %w", err))
	}
	banco, err := os.ReadFile(copia)
	if err != nil {
		return falhar(err)
	}
	emb, err := a.cfg.Cofre.ExportarEmbrulho()
	if err != nil {
		return falhar(err)
	}
	equipe, err := a.cfg.Cofre.ExportarSegredoEquipe()
	if err != nil {
		return falhar(err)
	}
	clientes, notas, _ := a.banco.Contagens(ctx)
	agora := a.cfg.Agora()
	arq, err := backup.Selar(ch, backup.Cabecalho{Criado: agora, App: "nfse-emissor " + a.cfg.Versao, Perfil: a.cfg.Perfil,
		Clientes: clientes, Notas: notas}, backup.Conteudo{Banco: banco, Cofre: emb, Equipe: equipe})
	if err != nil {
		return falhar(err)
	}
	nome := backup.NomeArquivo(agora)
	if err := dest.Enviar(ctx, nome, arq); err != nil {
		return falhar(fmt.Errorf("gravar em %s: %w", dest.Nome(), err))
	}
	a.gravarRegistro(ctx, cfgBackupUltimo, registroBackup{Quando: agora, Destino: dest.Nome(), Nome: nome, Tamanho: int64(len(arq)), OK: true})
	a.backupPedido.Store(0)
	if l, err := dest.Listar(ctx); err == nil {
		for _, c := range backup.ParaApagar(l, dps.FusoBrasilia) {
			_ = dest.Apagar(ctx, c.Nome)
		}
	}
	a.avisarTela()
	return nil
}

// testarRestauracao baixa a cópia mais recente e confere se ela abre (spec:
// "uma vez por mês o app baixa a última cópia e confere se ela abre").
func (a *App) testarRestauracao(ctx context.Context) error {
	ch, err := a.chaveBackup(ctx)
	if err != nil || ch == nil {
		return err
	}
	dest, err := a.destinoBackup(ctx)
	if err != nil || dest == nil {
		return err
	}
	resultado := registroBackup{Quando: a.cfg.Agora(), Destino: dest.Nome()}
	defer func() { a.gravarRegistro(ctx, cfgBackupTeste, resultado) }()
	l, err := dest.Listar(ctx)
	if err != nil || len(l) == 0 {
		resultado.Mensagem = "nenhuma cópia encontrada"
		return errors.New(resultado.Mensagem)
	}
	ultima := l[0]
	for _, c := range l {
		if c.Criado.After(ultima.Criado) {
			ultima = c
		}
	}
	resultado.Nome = ultima.Nome
	arq, err := dest.Baixar(ctx, ultima.Nome)
	if err != nil {
		resultado.Mensagem = err.Error()
		return err
	}
	conteudo, _, err := backup.AbrirComChave(ch.Valor, arq)
	if err != nil {
		resultado.Mensagem = err.Error()
		return err
	}
	if err := conferirBanco(ctx, conteudo.Banco); err != nil {
		resultado.Mensagem = err.Error()
		return err
	}
	resultado.OK = true
	return nil
}

// conferirBanco grava o banco num lugar temporário, abre e confere a integridade.
func conferirBanco(ctx context.Context, dados []byte) error {
	tmp, err := os.MkdirTemp("", "nfse-conferir-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	arq := filepath.Join(tmp, "nfse.db")
	if err := os.WriteFile(arq, dados, 0o600); err != nil {
		return err
	}
	s, err := store.Abrir(ctx, arq)
	if err != nil {
		return fmt.Errorf("a cópia não abre: %w", err)
	}
	defer s.Fechar()
	return s.Integro(ctx)
}

// ---------- Guardião: backup automático em segundo plano ----------

// pedirBackup marca que houve mudança importante (lote em produção, mês fechado).
func (a *App) pedirBackup() {
	a.backupPedido.CompareAndSwap(0, a.cfg.Agora().UnixNano())
}

func (a *App) iniciarGuardiao() {
	a.guardiaoMu.Lock()
	defer a.guardiaoMu.Unlock()
	if a.pararGuardiao != nil || a.banco == nil {
		return
	}
	ctx, cancelar := context.WithCancel(a.ctx)
	feito := make(chan struct{})
	a.pararGuardiao, a.guardiaoFeito = cancelar, feito
	go func() {
		defer close(feito)
		intervalo := a.cfg.IntervaloGuardiao
		if intervalo == 0 {
			intervalo = time.Minute
		}
		for {
			a.rodadaGuardiao(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(intervalo):
			}
		}
	}()
}

func (a *App) desligarGuardiao() {
	a.guardiaoMu.Lock()
	parar, feito := a.pararGuardiao, a.guardiaoFeito
	a.pararGuardiao, a.guardiaoFeito = nil, nil
	a.guardiaoMu.Unlock()
	if parar != nil {
		parar()
		<-feito
	}
}

func (a *App) rodadaGuardiao(ctx context.Context) {
	a.conferirComputadorAtivo(ctx, false)
	// Depois de restaurar: confere a numeração antes de liberar a fila.
	if p, _ := a.banco.Configuracao(ctx, cfgReconciliar); p == "sim" {
		if err := a.reconciliar(ctx); err != nil {
			return
		}
		a.iniciarFila()
		a.avisarTela()
	}
	a.decisaoBackupMu.Lock()
	defer a.decisaoBackupMu.Unlock()
	ch, err := a.chaveBackup(ctx)
	if err != nil || ch == nil {
		return
	}
	agora := a.cfg.Agora()
	ult, _ := a.lerRegistro(ctx, cfgBackupUltimo)
	erro, _ := a.lerRegistro(ctx, cfgBackupErro)
	pedido := a.backupPedido.Load()
	vencido := ult == nil || agora.Sub(ult.Quando) >= backupDiario
	pedidoMaduro := pedido != 0 && agora.Sub(time.Unix(0, pedido)) >= esperaDepoisDoLote
	if !vencido && !pedidoMaduro {
		a.talvezTestarRestauracao(ctx)
		return
	}
	if erro != nil && (ult == nil || erro.Quando.After(ult.Quando)) && agora.Sub(erro.Quando) < backupEsperaFalha {
		return // sem internet, pen drive fora…: tenta de novo daqui a pouco
	}
	if via, _ := a.banco.Configuracao(ctx, cfgBackupVia); via == "drive" && a.conexao != nil && !a.conexao.Online() {
		return // sem internet: o backup no Drive sai quando a conexão voltar
	}
	if err := a.fazerBackup(ctx); err == nil {
		a.talvezTestarRestauracao(ctx)
	} else {
		a.avisarTela()
	}
}

func (a *App) talvezTestarRestauracao(ctx context.Context) {
	r, _ := a.lerRegistro(ctx, cfgBackupTeste)
	if r == nil || a.cfg.Agora().Sub(r.Quando) >= testeRestauracao {
		_ = a.testarRestauracao(ctx)
	}
}

// avisarTela pede para a tela atualizar o status (rodapé, avisos).
func (a *App) avisarTela() {
	if a.cfg.Eventos != nil {
		a.cfg.Eventos(EventoBackup, a.statusBackup(a.ctx))
	}
}

// EventoBackup é o evento que a tela escuta quando o backup muda.
const EventoBackup = "backup"

// ---------- Restauração num computador novo ----------

// InfoRestauracao descreve a cópia escolhida.
type InfoRestauracao struct {
	OK       bool   `json:"ok"`
	Erro     string `json:"erro,omitempty"`
	Criado   string `json:"criado"`
	Clientes int    `json:"clientes"`
	Notas    int    `json:"notas"`
	App      string `json:"app"`
}

// LerBackup lê o cabeçalho de um arquivo de backup (sem senha).
func (a *App) LerBackup(arquivoB64 string) InfoRestauracao {
	b, err := base64.StdEncoding.DecodeString(semDataURL(arquivoB64))
	if err != nil {
		return InfoRestauracao{Erro: "arquivo ilegível"}
	}
	cab, err := backup.LerCabecalho(b)
	if err != nil {
		return InfoRestauracao{Erro: err.Error()}
	}
	return InfoRestauracao{OK: true, Criado: dataHora(cab.Criado), Clientes: cab.Clientes, Notas: cab.Notas, App: cab.App}
}

// RestaurarBackup restaura uma cópia num computador sem cofre: confere a
// senha de backup e a senha mestra (a da época da cópia), troca o banco,
// devolve a chave do cofre e abre o app. A emissão fica parada até a
// numeração ser conferida com o governo.
func (a *App) RestaurarBackup(arquivoB64, senhaBackup, senhaMestra string) Resultado {
	if a.erroBanco != nil {
		return falha(a.erroBanco)
	}
	if criado, err := a.cfg.Cofre.Criado(); err != nil {
		return falha(err)
	} else if criado {
		return falha(errors.New("este computador já tem um cofre: a restauração é para um computador novo (ou reinstalado)"))
	}
	b, err := base64.StdEncoding.DecodeString(semDataURL(arquivoB64))
	if err != nil {
		return falha(errors.New("arquivo ilegível"))
	}
	conteudo, _, err := backup.Abrir(senhaBackup, b)
	if err != nil {
		if errors.Is(err, backup.ErrSenhaErrada) {
			return errosCampo(map[string]string{"senhaBackup": err.Error()})
		}
		return falha(err)
	}
	if err := a.cfg.Cofre.ConferirEmbrulho(conteudo.Cofre, senhaMestra); err != nil {
		if errors.Is(err, cofre.ErrSenhaErrada) {
			return errosCampo(map[string]string{"senhaMestra": "senha mestra incorreta (use a que valia quando a cópia foi feita)"})
		}
		return falha(err)
	}
	if err := conferirBanco(a.ctx, conteudo.Banco); err != nil {
		return falha(err)
	}
	if err := a.substituirBanco(conteudo.Banco); err != nil {
		return falha(err)
	}
	if err := a.cfg.Cofre.ImportarEmbrulho(conteudo.Cofre); err != nil {
		return falha(err)
	}
	if len(conteudo.Equipe) > 0 {
		if err := a.cfg.Cofre.ImportarSegredoEquipe(conteudo.Equipe); err != nil {
			return falha(err)
		}
	}
	_ = a.banco.DefinirConfiguracao(a.ctx, cfgReconciliar, "sim")
	_ = a.banco.DefinirConfiguracao(a.ctx, cfgSerieTrocada, "nao")
	// Restaurou aqui: este passa a ser o computador que emite (o outro para).
	if dest, err := a.destinoBackup(a.ctx); err == nil && dest != nil {
		if meu, err := a.instalacaoID(); err == nil {
			_ = a.marcarAtivo(a.ctx, dest, meu)
		}
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Backup restaurado", 0, 0, "")
	return a.AbrirCofre(senhaMestra)
}

// substituirBanco troca o arquivo do banco pelo da cópia (o atual fica guardado ao lado).
func (a *App) substituirBanco(dados []byte) error {
	caminho := a.caminhoBanco
	if caminho == "" {
		return errors.New("banco sem caminho")
	}
	if err := a.banco.Fechar(); err != nil {
		return err
	}
	novo := caminho + ".restaurando"
	if err := os.WriteFile(novo, dados, 0o600); err != nil {
		return err
	}
	_ = os.Rename(caminho, caminho+".antes-da-restauracao")
	for _, s := range []string{"-wal", "-shm"} {
		_ = os.Remove(caminho + s)
	}
	if err := os.Rename(novo, caminho); err != nil {
		return err
	}
	b, err := store.Abrir(a.ctx, caminho)
	if err != nil {
		return err
	}
	a.banco = b
	return nil
}

// reconciliacaoPendente devolve o aviso enquanto a numeração não foi conferida.
func (a *App) reconciliacaoPendente(ctx context.Context) string {
	if p, _ := a.banco.Configuracao(ctx, cfgReconciliar); p == "sim" {
		return "Conferindo a numeração com o governo depois da restauração: a emissão volta sozinha em instantes."
	}
	return ""
}

// reconciliar consulta no governo os números depois do último conhecido de
// cada cliente: o que já existe lá (notas emitidas depois da cópia) faz o
// próximo número andar, para nunca repetir número.
func (a *App) reconciliar(ctx context.Context) error {
	clis, err := a.banco.ListarClientes(ctx)
	if err != nil {
		return err
	}
	for i := range clis {
		cli := &clis[i]
		c, err := a.certificadoParaGoverno(ctx, cli.ID)
		if err != nil {
			continue // sem certificado não emite; nada a conferir agora
		}
		api, err := a.clienteSefin(c, cli.Ambiente)
		if err != nil {
			return err
		}
		inicio, err := a.banco.ProximoNumero(ctx, cli.CNPJ, cli.Municipio, cli.Serie)
		if err != nil {
			return err
		}
		prox := inicio
		trazidas := 0
		var falhas []string
		for prox-inicio < limiteReconciliar {
			id := dps.ID(cli.Municipio, cli.CNPJ, cli.Serie, prox)
			existe, err := api.DPSExiste(ctx, id)
			if err != nil {
				return err
			}
			if !existe {
				break
			}
			// Traz a nota para o histórico (spec: "importa as notas que faltam").
			ok, err := a.trazerDoGoverno(ctx, cli, api, id)
			switch {
			case errors.Is(err, sefin.ErrSemResposta):
				return err // sem resposta: a reconciliação inteira tenta de novo depois
			case err != nil:
				falhas = append(falhas, fmt.Sprintf("nº %d: %v", prox, err))
			case ok:
				trazidas++
			}
			prox++
		}
		if prox > inicio {
			if err := a.banco.AjustarProximoNumero(ctx, cli.CNPJ, cli.Municipio, cli.Serie, prox); err != nil {
				return err
			}
			detalhe := fmt.Sprintf("%s emitidas depois da cópia (nº %d a %d); %d trazidas do governo para o histórico",
				plural(int(prox-inicio), "nota", "notas"), inicio, prox-1, trazidas)
			if len(falhas) > 0 {
				detalhe += ". Não deu para trazer: " + strings.Join(falhas, "; ")
			}
			_ = a.auditar(ctx, "sistema", "Numeração conferida depois da restauração", cli.ID, 0, detalhe)
		}
	}
	// Série própria deste computador (spec: "cada instalação usa uma série de
	// DPS própria, então os números nunca colidem"): o computador de onde veio
	// o backup continua na série dele; este passa para uma série livre.
	if trocada, _ := a.banco.Configuracao(ctx, cfgSerieTrocada); trocada == "sim" {
		return a.banco.DefinirConfiguracao(ctx, cfgReconciliar, "nao")
	}
	for i := range clis {
		cli := &clis[i]
		nova, err := a.banco.SerieLivre(ctx, cli.CNPJ, cli.Municipio, cli.Serie)
		if err != nil {
			return err
		}
		if err := a.banco.DefinirSerie(ctx, cli.ID, nova); err != nil {
			return err
		}
		_ = a.auditar(ctx, "sistema", "Série própria deste computador", cli.ID, 0,
			fmt.Sprintf("série %d → %d depois da restauração (o outro computador segue na série %d; os números não colidem)",
				cli.Serie, nova, cli.Serie))
	}
	if err := a.banco.DefinirConfiguracao(ctx, cfgSerieTrocada, "sim"); err != nil {
		return err
	}
	return a.banco.DefinirConfiguracao(ctx, cfgReconciliar, "nao")
}

// ---------- auxiliares ----------

// semDataURL tira o "data:...;base64," que o leitor de arquivos da tela põe na frente.
func semDataURL(s string) string {
	if strings.HasPrefix(s, "data:") {
		if i := strings.Index(s, ","); i >= 0 {
			return s[i+1:]
		}
	}
	return s
}

func quandoRelativo(t, agora time.Time) string {
	t, agora = t.In(dps.FusoBrasilia), agora.In(dps.FusoBrasilia)
	hoje := time.Date(agora.Year(), agora.Month(), agora.Day(), 0, 0, 0, 0, dps.FusoBrasilia)
	switch {
	case !t.Before(hoje):
		return "hoje " + t.Format("15:04")
	case !t.Before(hoje.AddDate(0, 0, -1)):
		return "ontem " + t.Format("15:04")
	default:
		return t.Format("02/01/2006 15:04")
	}
}

func tamanho(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n/(1<<10))
	default:
		return fmt.Sprintf("%d bytes", n)
	}
}

// trazerDoGoverno baixa a NFS-e da DPS e grava a nota no histórico (se ainda
// não estiver). Confere que a nota é mesmo desta DPS e deste cliente.
func (a *App) trazerDoGoverno(ctx context.Context, cli *clientes.Cliente, api *sefin.Cliente, id string) (bool, error) {
	chave, err := api.ConsultarDPS(ctx, id)
	if err != nil {
		return false, err
	}
	xml, err := api.ConsultarNFSe(ctx, chave)
	if err != nil {
		return false, err
	}
	l, err := nfselida.Ler(xml)
	if err != nil {
		return false, err
	}
	if l.DPSID != id || l.CNPJ != cli.CNPJ {
		return false, fmt.Errorf("a NFS-e devolvida não é da DPS %s", id)
	}
	return a.banco.ImportarNotaDoGoverno(ctx, cli.ID, l, chave, xml)
}
