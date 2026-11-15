// Command provadps é a prova técnica da etapa 1: abre um .pfx, monta uma DPS
// de teste, assina, confere a assinatura, valida no XSD e mostra o XML.
// Só envia ao governo com --enviar, e sempre para a PRODUÇÃO RESTRITA.
//
// Exemplos:
//
//	NFSE_PFX_SENHA=... provadps --pfx empresa.pfx --regime mei --valor 10,00
//	provadps --pfx empresa.pfx --regime me-epp --apuracao 1 --ptottribsn 6,00 --enviar
//	provadps --pfx empresa.pfx --reenviar DPS3513801... --enviar
//
// A numeração fica num banco local; um reenvio usa sempre o mesmo Id da DPS.
package main

import (
	"context"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/beevik/etree"
	"golang.org/x/sync/errgroup"
	"golang.org/x/term"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/cert/icpbrasil"
	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/store"
	"github.com/leandrodaf/nfse-emissor/internal/xmlsig"
	"github.com/leandrodaf/nfse-emissor/internal/xsd"
)

const versaoAplicativo = "nfse-emissor 0.1.0"

// A etapa 1 nunca emite em produção.
const amb = ambiente.ProducaoRestrita

// dependencias que os testes substituem (ACs falsas, servidor falso, relógio).
type dependencias struct {
	icp            *icpbrasil.Conjunto
	raizesServidor *x509.CertPool
	agora          func() time.Time
	lerSenha       func() (string, error)
}

func main() {
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt)
	defer parar()
	deps := dependencias{agora: time.Now, lerSenha: senhaDoAmbienteOuTerminal}
	os.Exit(executar(ctx, os.Args[1:], os.Stdout, os.Stderr, deps))
}

type opcoes struct {
	pfx, cnpj, banco, urlBase             string
	regime, im                            string
	apuracao                              int
	pTotTribSN                            string
	serie                                 int
	municipio, localPrestacao             string
	cTribNac, cNBS, descricao, valor      string
	competencia                           string
	tomadorDoc, tomadorNome, tomadorEmail string
	enviar                                bool
	reenviar                              string
	indentado                             bool
}

func lerOpcoes(args []string, stderr io.Writer) (*opcoes, error) {
	fs := flag.NewFlagSet("provadps", flag.ContinueOnError)
	fs.SetOutput(stderr)
	o := &opcoes{}
	fs.StringVar(&o.pfx, "pfx", "", "arquivo .pfx/.p12 do certificado A1 (obrigatório); senha em NFSE_PFX_SENHA ou digitada")
	fs.StringVar(&o.cnpj, "cnpj", "", "CNPJ do cliente (padrão: o do certificado)")
	fs.StringVar(&o.banco, "banco", bancoPadrao(), "banco SQLite local com a numeração")
	fs.StringVar(&o.urlBase, "url-base", "", "URL base da Sefin (padrão: produção restrita)")
	fs.StringVar(&o.regime, "regime", "mei", "mei ou me-epp")
	fs.StringVar(&o.im, "im", "", "inscrição municipal (obrigatória se houver cadastro no CNC do município)")
	fs.IntVar(&o.apuracao, "apuracao", 1, "ME/EPP: regime de apuração do Simples (1, 2 ou 3)")
	fs.StringVar(&o.pTotTribSN, "ptottribsn", "", "ME/EPP: % aproximado de tributos do Simples, ex.: 6,00")
	fs.IntVar(&o.serie, "serie", 1, "série da DPS (1 a 49999)")
	fs.StringVar(&o.municipio, "municipio", "3513801", "código IBGE do município emissor (Diadema = 3513801)")
	fs.StringVar(&o.localPrestacao, "local-prestacao", "", "código IBGE do local da prestação (padrão: o município emissor)")
	fs.StringVar(&o.cTribNac, "ctribnac", "060101", "código de tributação nacional (cabeleireiro = 060101)")
	fs.StringVar(&o.cNBS, "cnbs", "", "código NBS (9 dígitos), opcional")
	fs.StringVar(&o.descricao, "descricao", "Serviço de teste — prova técnica", "descrição do serviço")
	fs.StringVar(&o.valor, "valor", "1,00", "valor do serviço, ex.: 85,00")
	fs.StringVar(&o.competencia, "competencia", "", "data do serviço dd/mm/aaaa (padrão: hoje)")
	fs.StringVar(&o.tomadorDoc, "tomador-doc", "", "CPF ou CNPJ do tomador, opcional")
	fs.StringVar(&o.tomadorNome, "tomador-nome", "", "nome do tomador (obrigatório com documento)")
	fs.StringVar(&o.tomadorEmail, "tomador-email", "", "e-mail do tomador, opcional")
	fs.BoolVar(&o.enviar, "enviar", false, "envia de verdade para a produção restrita do governo")
	fs.StringVar(&o.reenviar, "reenviar", "", "Id de uma DPS já gravada: reenvia o MESMO XML (nunca gera número novo)")
	fs.BoolVar(&o.indentado, "indentado", false, "mostra o XML com quebras de linha (só para leitura; o enviado é compacto)")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if o.pfx == "" {
		return nil, errors.New("informe --pfx")
	}
	if fs.NArg() > 0 {
		return nil, fmt.Errorf("argumento inesperado: %s", fs.Arg(0))
	}
	return o, nil
}

func executar(ctx context.Context, args []string, stdout, stderr io.Writer, deps dependencias) int {
	o, err := lerOpcoes(args, stderr)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(stderr, "erro:", err)
		}
		return 2
	}
	if err := rodar(ctx, o, stdout, stderr, deps); err != nil {
		fmt.Fprintln(stderr, "erro:", err)
		return 1
	}
	return 0
}

func rodar(ctx context.Context, o *opcoes, stdout, stderr io.Writer, deps dependencias) error {
	log := func(format string, a ...any) { fmt.Fprintf(stderr, format+"\n", a...) }
	log("Ambiente: %s", amb.Rotulo())

	// 1. Certificado.
	pfx, err := os.ReadFile(o.pfx)
	if err != nil {
		return fmt.Errorf("ler o certificado: %w", err)
	}
	senha, err := deps.lerSenha()
	if err != nil {
		return err
	}
	certificado, err := cert.Abrir(pfx, senha)
	if err != nil {
		return err
	}
	cnpj := certificado.CNPJ
	if o.cnpj != "" {
		if cnpj, err = documento.NormalizarCNPJ(o.cnpj); err != nil {
			return fmt.Errorf("--cnpj: %w", err)
		}
	}
	if err := certificado.Validar(cert.Opcoes{CNPJEsperado: cnpj, Agora: deps.agora(), ICP: deps.icp}); err != nil {
		return err
	}
	log("Certificado OK: %s | AC: %s | válido até %s", certificado.Titular(), certificado.Emissor(),
		certificado.ValidoAte().In(dps.FusoBrasilia).Format("02/01/2006"))

	// 2. Banco local com a numeração.
	if err := os.MkdirAll(filepath.Dir(o.banco), 0o700); err != nil {
		return err
	}
	banco, err := store.Abrir(ctx, o.banco)
	if err != nil {
		return err
	}
	defer banco.Fechar()

	// 3. DPS: nova (reserva número + monta + assina + confere) ou reenvio da gravada.
	var reg *store.Registro
	if o.reenviar != "" {
		if reg, err = banco.Buscar(ctx, o.reenviar); err != nil {
			return fmt.Errorf("--reenviar %s: %w", o.reenviar, err)
		}
		if reg.CNPJ != cnpj {
			return fmt.Errorf("a DPS %s é do CNPJ %s, não do certificado informado", reg.ID, reg.CNPJ)
		}
		if err := conferir(reg.XMLAssinado, reg.Ambiente, certificado); err != nil {
			return fmt.Errorf("a DPS gravada não passou na conferência: %w", err)
		}
		log("Reenvio da DPS gravada %s (estado: %s); nenhum número novo foi gerado", reg.ID, reg.Estado)
	} else {
		d, err := montarDPS(o, cnpj, deps.agora())
		if err != nil {
			return err
		}
		reserva := store.Reserva{Ambiente: amb, CNPJ: cnpj, Municipio: d.MunicipioEmissor, Serie: d.Serie}
		reg, err = banco.Reservar(ctx, reserva, func(numero int64) (string, []byte, error) {
			d.Numero = numero
			m, err := dps.Montar(d)
			if err != nil {
				return "", nil, err
			}
			assinado, err := xmlsig.Assinar(m.XML, "infDPS", certificado.Signer(), certificado.Folha)
			if err != nil {
				return "", nil, err
			}
			return m.ID, assinado, conferir(assinado, amb, certificado)
		})
		if err != nil {
			return err
		}
		log("DPS %s gravada (série %d, número %d)", reg.ID, reg.Serie, reg.Numero)
	}
	log("Assinatura conferida localmente e XML válido no XSD (%s)", reg.Ambiente.Rotulo())

	if err := mostrarXML(stdout, reg.XMLAssinado, o.indentado); err != nil {
		return err
	}

	if !o.enviar {
		log("Nada foi enviado. Use --enviar para mandar à produção restrita.")
		return nil
	}
	return enviar(ctx, o, reg, banco, certificado, deps, log)
}

// conferir verifica a assinatura e valida no XSD ao mesmo tempo (goroutines).
func conferir(xml []byte, a ambiente.Ambiente, c *cert.Certificado) error {
	var g errgroup.Group
	g.Go(func() error {
		usado, err := xmlsig.Verificar(xml)
		if err != nil {
			return err
		}
		if !usado.Equal(c.Folha) {
			return errors.New("a DPS foi assinada com outro certificado")
		}
		return nil
	})
	g.Go(func() error { return xsd.ValidarDPS(a, xml) })
	return g.Wait()
}

func enviar(ctx context.Context, o *opcoes, reg *store.Registro, banco *store.Store,
	certificado *cert.Certificado, deps dependencias, log func(string, ...any)) error {

	cli, err := sefin.Novo(certificado.TLS(), sefin.Opcoes{
		Ambiente: amb, BaseURL: o.urlBase, RaizesServidor: deps.raizesServidor, UserAgent: versaoAplicativo,
	})
	if err != nil {
		return err
	}

	switch reg.Estado {
	case store.Emitida:
		log("Esta DPS já virou NFS-e (chave %s). Nada a enviar.", reg.ChaveAcesso)
		return nil
	case store.Rejeitada:
		return errors.New("DPS rejeitada: corrija os dados e gere a DPS corrigida com o mesmo número (próxima etapa)")
	case store.Enviando:
		return errors.New("DPS marcada como 'enviando' (outro envio em andamento ou interrompido): ela será tratada como incerta pela fila")
	}

	// Antes de enviar, pergunta ao governo se a DPS já virou nota.
	existe, err := cli.DPSExiste(ctx, reg.ID)
	if err != nil {
		return fmt.Errorf("consultar a DPS antes de enviar: %w", err)
	}
	if err := banco.MudarEstado(ctx, reg.ID, reg.Estado, store.Enviando, ""); err != nil {
		return err
	}
	if existe {
		return registrarJaEmitida(ctx, cli, banco, reg.ID, log)
	}

	log("Enviando a DPS %s para a produção restrita...", reg.ID)
	emissao, err := cli.Emitir(ctx, reg.XMLAssinado)
	var rej *sefin.Rejeicao
	switch {
	case err == nil:
		_ = banco.RegistrarTentativa(ctx, reg.ID, "emitida", emissao.ChaveAcesso)
		if err := banco.RegistrarNFSe(ctx, reg.ID, store.Enviando, emissao.ChaveAcesso, emissao.NFSeXML); err != nil {
			return err
		}
		log("NFS-e emitida! Chave de acesso: %s", emissao.ChaveAcesso)
		for _, a := range emissao.Alertas {
			log("Alerta: %s", a)
		}
		return nil
	case errors.As(err, &rej) && rej.Tem("E0014"):
		// O governo diz que esta DPS já virou nota: só registrar.
		_ = banco.RegistrarTentativa(ctx, reg.ID, "ja-emitida", err.Error())
		return registrarJaEmitida(ctx, cli, banco, reg.ID, log)
	case errors.As(err, &rej):
		_ = banco.RegistrarTentativa(ctx, reg.ID, "rejeitada", err.Error())
		if e := banco.MudarEstado(ctx, reg.ID, store.Enviando, store.Rejeitada, ""); e != nil {
			return e
		}
		return err
	default:
		// Sem resposta ou erro do servidor: incerta. Reenvio só com --reenviar e o mesmo Id.
		_ = banco.RegistrarTentativa(ctx, reg.ID, "incerta", err.Error())
		if e := banco.MudarEstado(ctx, reg.ID, store.Enviando, store.Incerta, ""); e != nil {
			return e
		}
		return fmt.Errorf("%w\nA DPS ficou INCERTA. Para tentar de novo, sem gerar número novo:\n  provadps --pfx %s --reenviar %s --enviar",
			err, o.pfx, reg.ID)
	}
}

func registrarJaEmitida(ctx context.Context, cli *sefin.Cliente, banco *store.Store, id string, log func(string, ...any)) error {
	chave, err := cli.ConsultarDPS(ctx, id)
	if err != nil {
		// Volta para incerta: sabemos que existe, mas não temos a chave ainda.
		_ = banco.MudarEstado(ctx, id, store.Enviando, store.Incerta, "")
		return fmt.Errorf("a DPS já virou NFS-e, mas a consulta da chave falhou: %w", err)
	}
	if err := banco.MudarEstado(ctx, id, store.Enviando, store.Emitida, chave); err != nil {
		return err
	}
	log("A DPS %s já tinha virado NFS-e (chave %s). Nenhuma nota nova foi gerada.", id, chave)
	return nil
}

func montarDPS(o *opcoes, cnpj string, agora time.Time) (dps.DPS, error) {
	// dhEmi um pouco no passado: a Sefin recusa emissão posterior ao processamento (E0008).
	emissao := agora.Add(-30 * time.Second)
	competencia := emissao.In(dps.FusoBrasilia)
	if o.competencia != "" {
		c, err := time.ParseInLocation("02/01/2006", o.competencia, dps.FusoBrasilia)
		if err != nil {
			return dps.DPS{}, fmt.Errorf("--competencia: use dd/mm/aaaa (%v)", err)
		}
		competencia = c
	}
	valor, err := lerCentesimos(o.valor)
	if err != nil {
		return dps.DPS{}, fmt.Errorf("--valor: %w", err)
	}
	local := o.localPrestacao
	if local == "" {
		local = o.municipio
	}
	d := dps.DPS{
		Ambiente:         amb,
		Emissao:          emissao,
		VersaoAplicativo: versaoAplicativo,
		Serie:            o.serie,
		Competencia:      competencia,
		MunicipioEmissor: o.municipio,
		Prestador:        dps.Prestador{CNPJ: cnpj, IM: o.im},
		Servico: dps.Servico{
			CodigoTributacaoNacional: o.cTribNac, CodigoNBS: o.cNBS,
			Descricao: o.descricao, MunicipioPrestacao: local,
		},
		Valor: dps.Centavos(valor),
	}
	switch strings.ToLower(o.regime) {
	case "mei":
		d.Prestador.Regime = dps.MEI
	case "me-epp", "meepp", "me/epp":
		d.Prestador.Regime = dps.MEEPP
		d.Prestador.Apuracao = dps.RegimeApuracao(o.apuracao)
		if o.pTotTribSN != "" {
			p, err := lerCentesimos(o.pTotTribSN)
			if err != nil {
				return dps.DPS{}, fmt.Errorf("--ptottribsn: %w", err)
			}
			pp := dps.Percentual(p)
			d.Prestador.PercentualTributosSN = &pp
		}
	default:
		return dps.DPS{}, fmt.Errorf("--regime deve ser mei ou me-epp, não %q", o.regime)
	}
	if o.tomadorDoc != "" || o.tomadorNome != "" {
		d.Tomador = &dps.Tomador{Documento: o.tomadorDoc, Nome: o.tomadorNome, Email: o.tomadorEmail}
	}
	return d, nil
}

// lerCentesimos lê "85", "85,5", "85,50" ou "85.50" como inteiro em centésimos.
// Sem separador de milhar, para não haver ambiguidade.
func lerCentesimos(s string) (int64, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "R$"))
	s = strings.ReplaceAll(s, ",", ".")
	inteiro, frac, temFrac := strings.Cut(s, ".")
	if inteiro == "" || strings.Contains(frac, ".") || len(frac) > 2 || (temFrac && frac == "") {
		return 0, fmt.Errorf("valor inválido %q (use 85,00, sem separador de milhar)", s)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	n, err := strconv.ParseInt(inteiro+frac, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("valor inválido %q", s)
	}
	return n, nil
}

func mostrarXML(w io.Writer, xml []byte, indentado bool) error {
	if !indentado {
		_, err := fmt.Fprintf(w, "%s\n", xml)
		return err
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xml); err != nil {
		return err
	}
	doc.Indent(2)
	_, err := doc.WriteTo(w)
	return err
}

func senhaDoAmbienteOuTerminal() (string, error) {
	if s, ok := os.LookupEnv("NFSE_PFX_SENHA"); ok {
		return s, nil
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("informe a senha do certificado em NFSE_PFX_SENHA ou rode num terminal")
	}
	fmt.Fprint(os.Stderr, "Senha do certificado: ")
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("ler senha: %w", err)
	}
	return string(b), nil
}

func bancoPadrao() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "provadps.db"
	}
	return filepath.Join(dir, "nfse-emissor", "provadps.db")
}
