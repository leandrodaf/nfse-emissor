package main

import (
	"context"
	"crypto/x509"
	"embed"
	"errors"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/leandrodaf/nfse-emissor/internal/aplicacao"
	"github.com/leandrodaf/nfse-emissor/internal/atualizacao"
	"github.com/leandrodaf/nfse-emissor/internal/cert/icpbrasil"
	"github.com/leandrodaf/nfse-emissor/internal/certdev"
	"github.com/leandrodaf/nfse-emissor/internal/conexao"
	"github.com/leandrodaf/nfse-emissor/internal/edicao"
	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/google"
	"github.com/leandrodaf/nfse-emissor/internal/simulador"
)

// Versao do aplicativo; também vai no campo verAplic da DPS.
const Versao = "1.10.0"

// Credenciais do "Entrar com Google" (app de computador no Google Cloud). Vêm
// do build (-ldflags "-X main.googleClientID=… -X main.googleClientSecret=…",
// segredos do GitHub no CI) ou, no desenvolvimento, das variáveis
// NFSE_EMISSOR_GOOGLE_CLIENT_ID e NFSE_EMISSOR_GOOGLE_CLIENT_SECRET. Nunca no
// repositório. Sem elas o botão some e valem a senha de app e a pasta.
var googleClientID, googleClientSecret string

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// NFSE_EMISSOR_PERFIL=dev separa banco e cofre do uso real (desenvolvimento).
	perfil := os.Getenv("NFSE_EMISSOR_PERFIL")
	if !aplicacao.PerfilValido(perfil) {
		println("NFSE_EMISSOR_PERFIL inválido: use letras minúsculas, números e hífen")
		os.Exit(2)
	}
	// "nfse-emissor mcp": ponte do assistente de IA (Claude etc.) com o app
	// aberto. O assistente inicia este comando e fala por stdin/stdout.
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		os.Exit(rodarPonteMCP(perfil))
	}
	var ctxJanela context.Context
	cfg := aplicacao.Config{
		Versao: Versao,
		Perfil: perfil,
		// Avisos em tempo real para a tela (ex.: andamento da fila).
		Eventos: func(nome string, dados any) {
			if ctxJanela != nil {
				runtime.EventsEmit(ctxJanela, nome, dados)
			}
		},
		Google: google.Credenciais{
			ClientID:     primeiroNaoVazio(os.Getenv("NFSE_EMISSOR_GOOGLE_CLIENT_ID"), googleClientID),
			ClientSecret: primeiroNaoVazio(os.Getenv("NFSE_EMISSOR_GOOGLE_CLIENT_SECRET"), googleClientSecret),
		},
		// Edição da loja (-tags loja): a loja atualiza e o assistente não
		// escreve na configuração de outros apps (docs/lojas.md).
		Loja: edicao.Loja,
		// Login do Google no navegador padrão do sistema.
		AbrirNavegador: func(url string) error {
			if ctxJanela == nil {
				return errors.New("janela ainda não abriu")
			}
			runtime.BrowserOpenURL(ctxJanela, url)
			return nil
		},
		// Percebe quando cai a internet: o app continua e integra quando voltar.
		SondarConexao: conexao.SondarTCP(conexao.EnderecosPadrao...),
		// Seletor de pasta nativo (backup).
		EscolherPasta: func(titulo string) (string, error) {
			return runtime.OpenDirectoryDialog(ctxJanela, runtime.OpenDialogOptions{Title: titulo, CanCreateDirectories: true})
		},
		// "Salvar como" nativo de cada sistema.
		SalvarArquivo: func(nome string, conteudo []byte) (string, error) {
			caminho, err := runtime.SaveFileDialog(ctxJanela, runtime.SaveDialogOptions{DefaultFilename: nome})
			if err != nil || caminho == "" {
				return "", err
			}
			return caminho, os.WriteFile(caminho, conteudo, 0o644)
		},
	}
	// Aviso de versão nova: lê a última release pública do app no GitHub.
	// Na edição da loja não existe (quem atualiza é a loja).
	if !edicao.Loja {
		cfg.UltimaVersao = func(ctx context.Context) (atualizacao.Release, error) {
			return atualizacao.Ultima(ctx, nil, atualizacao.URLPadrao)
		}
	}
	// "dev" e "dev-<nome>" são de desenvolvimento: cada nome tem banco e cofre
	// próprios (ex.: dev-conferencia para conferir telas sem tocar no dev).
	if perfil == "dev" || strings.HasPrefix(perfil, "dev-") {
		if err := configurarDesenvolvimento(&cfg); err != nil {
			println("Erro no perfil dev:", err.Error())
			os.Exit(2)
		}
	} else if os.Getenv("NFSE_EMISSOR_SIMULAR") != "" {
		println("NFSE_EMISSOR_SIMULAR só vale com NFSE_EMISSOR_PERFIL=dev (ou dev-<nome>)")
		os.Exit(2)
	}
	app := aplicacao.Nova(cfg)

	err := wails.Run(&options.App{
		Title:     aplicacao.NomeApp,
		Width:     1240,
		Height:    820,
		MinWidth:  980,
		MinHeight: 640,
		// Menus nativos no Mac (app, Editar, Ir, Janela) com atalhos.
		Menu: menuDoApp(&ctxJanela),
		// Fechar com notas na fila pergunta antes (caixa de diálogo do sistema).
		OnBeforeClose: confirmarFechar(app),
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		// Fundo transparente no Mac e no Windows (o vidro da janela aparece na
		// barra lateral); no Linux, branco (lá não há translucidez confiável).
		BackgroundColour: corDeFundo(),
		// Mac: barra de título transparente com os botões da janela embutidos
		// no conteúdo (como Finder, Mail e Notas), janela translúcida e tema do
		// sistema (claro/escuro).
		Mac: &mac.Options{
			TitleBar: mac.TitleBarHiddenInset(),
			Preferences: &mac.Preferences{
				FullscreenEnabled: mac.Enabled,
			},
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			About: &mac.AboutInfo{
				Title:   aplicacao.NomeApp,
				Message: "Versão " + Versao + rotuloEdicao() + "\nEmissão de NFS-e pelo Sistema Nacional.\n\nCriado por " + aplicacao.Autor + "\n" + aplicacao.AutorURL,
			},
		},
		// Windows 11: material Mica (o equivalente ao vidro do Mac) e tema do sistema.
		Windows: &windows.Options{
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			BackdropType:         windows.Mica,
			Theme:                windows.SystemDefault,
		},
		Linux: &linux.Options{
			ProgramName:      "nfse-emissor",
			WebviewGpuPolicy: linux.WebviewGpuPolicyOnDemand,
		},
		// Uma janela só: duas instâncias teriam duas filas e poderiam duplicar
		// numeração (risco nº 1 da spec). A segunda só traz a primeira para frente.
		// No wails dev a trava fica desligada (ver instancia_dev.go).
		SingleInstanceLock: travaDeInstancia(func() {
			if ctxJanela != nil {
				runtime.WindowUnminimise(ctxJanela)
				runtime.Show(ctxJanela)
			}
		}),
		OnStartup: func(ctx context.Context) {
			ctxJanela = ctx
			aplicacao.Iniciar(app, ctx)
		},
		OnShutdown: func(context.Context) {
			aplicacao.Encerrar(app)
		},
		Bind: []interface{}{app},
	})
	if err != nil {
		println("Erro:", err.Error())
	}
}

// configurarDesenvolvimento: no perfil dev o app confia também na AC de teste
// (certificados de cmd/gerarcertdev) e, com NFSE_EMISSOR_SIMULAR=1, fala com
// um governo simulado dentro do próprio app em vez da produção restrita.
func configurarDesenvolvimento(cfg *aplicacao.Config) error {
	pasta, err := aplicacao.PastaDados("dev")
	if err != nil {
		return err
	}
	ac, err := certdev.CarregarOuCriar(pasta)
	if err != nil {
		return err
	}
	oficial := icpbrasil.Oficial()
	cfg.ICP = icpbrasil.NovoConjunto(slices.Concat(oficial.Raizes(), []*x509.Certificate{ac.Cert}), oficial.Intermediarias())
	// Login do Google no perfil dev: credenciais num arquivo só do usuário,
	// fora do repositório (<pasta dev>/google-oauth.env, permissão 600).
	if cfg.Google.ClientID == "" {
		if id, segredo := lerCredenciaisGoogle(filepath.Join(pasta, "google-oauth.env")); id != "" {
			cfg.Google = google.Credenciais{ClientID: id, ClientSecret: segredo}
		}
	}
	if os.Getenv("NFSE_EMISSOR_SIMULAR") == "1" {
		gov := simulador.Novo()
		cfg.OpcoesSefin = gov.Opcoes
		cfg.RotuloAmbiente = "SIMULADOR LOCAL — nada vai para o governo"
		// E-mails também não saem: ficam como .eml na pasta de dados.
		cfg.EnviarEmail = email.GravarEmPasta(filepath.Join(pasta, "emails-simulados"))
		// O e-mail de teste vai só para o próprio remetente: sai de verdade,
		// para dar para conferir a conta (Gmail com senha de app etc.).
		cfg.EnviarEmailTeste = func(ctx context.Context, c email.Conta, m email.Mensagem) error {
			return email.Enviar(ctx, c, m, nil)
		}
	}
	return nil
}

// rotuloEdicao: " (Edição da loja)" na janela Sobre do Mac; "" fora da loja.
func rotuloEdicao() string {
	if n := edicao.Nome(); n != "" {
		return " (" + n + ")"
	}
	return ""
}

func primeiroNaoVazio(v ...string) string {
	for _, x := range v {
		if x != "" {
			return x
		}
	}
	return ""
}

func corDeFundo() *options.RGBA {
	if goruntime.GOOS == "linux" {
		return &options.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
	return &options.RGBA{R: 0, G: 0, B: 0, A: 0}
}

// lerCredenciaisGoogle lê NFSE_EMISSOR_GOOGLE_CLIENT_ID/SECRET de um arquivo KEY=VALOR.
func lerCredenciaisGoogle(arquivo string) (id, segredo string) {
	b, err := os.ReadFile(arquivo)
	if err != nil {
		return "", ""
	}
	for _, linha := range strings.Split(string(b), "\n") {
		chave, valor, ok := strings.Cut(strings.TrimSpace(linha), "=")
		if !ok {
			continue
		}
		switch chave {
		case "NFSE_EMISSOR_GOOGLE_CLIENT_ID":
			id = strings.TrimSpace(valor)
		case "NFSE_EMISSOR_GOOGLE_CLIENT_SECRET":
			segredo = strings.TrimSpace(valor)
		}
	}
	return id, segredo
}
