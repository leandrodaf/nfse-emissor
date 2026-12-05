package simulador

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/distribuicao"
	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

// Distribuição de DF-e falsa: GET /contribuintes/DFe/{NSU}, como o ADN.
//
// Cada nota emitida no simulador e cada evento registrado entram na
// distribuição de todos os atores da nota (prestador e tomador). Na primeira
// consulta de um CNPJ, o simulador inventa algumas notas "recebidas" (o
// cliente como tomador, uma cancelada e uma emitida por ele fora do Notefy),
// para o perfil dev mostrar a tela de notas recebidas com dados.

// dfeSimulado é um documento na distribuição falsa.
type dfeSimulado struct {
	nsu        int64
	chave      string
	tipo       string // "NFSE" | "EVENTO"
	tipoEvento string
	xml        []byte
	gerado     time.Time
	atores     []string
}

// ConsultasDFe conta as chamadas à distribuição (para os testes).
func (g *Governo) ConsultasDFe() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.consultasDFe
}

// RecusarProcuracao faz a distribuição recusar consultas de outro CNPJ (E2245).
func (g *Governo) RecusarProcuracao(recusar bool) {
	g.mu.Lock()
	g.recusarProcuracao = recusar
	g.mu.Unlock()
}

// FalharDistribuicao faz as próximas n consultas à distribuição responderem 503.
func (g *Governo) FalharDistribuicao(n int) {
	g.mu.Lock()
	g.falharDFe = n
	g.mu.Unlock()
}

// SemNotasInventadas desliga as notas inventadas na primeira consulta.
func (g *Governo) SemNotasInventadas() {
	g.mu.Lock()
	g.semInventar = true
	g.mu.Unlock()
}

// registrarDFe põe um documento na distribuição (com g.mu travado).
func (g *Governo) registrarDFe(chave, tipo, tipoEvento string, x []byte, atores ...string) {
	g.ultimoNSU++
	limpos := make([]string, 0, len(atores))
	for _, a := range atores {
		if a = documento.Limpar(a); a != "" {
			limpos = append(limpos, a)
		}
	}
	g.dfe = append(g.dfe, dfeSimulado{nsu: g.ultimoNSU, chave: chave, tipo: tipo, tipoEvento: tipoEvento, xml: x,
		gerado: time.Now(), atores: limpos})
}

// atoresDaNota: prestador e tomador da NFS-e (para a distribuição).
func atoresDaNota(nfse []byte) []string {
	r, err := distribuicao.LerNFSe(nfse)
	if err != nil {
		return nil
	}
	return []string{r.Prestador.Documento, r.Tomador.Documento, r.Intermediario.Documento}
}

// atoresDaChave procura os atores de uma nota já distribuída (com g.mu travado).
func (g *Governo) atoresDaChave(chave string) []string {
	for _, d := range g.dfe {
		if d.chave == chave && d.tipo == "NFSE" {
			return d.atores
		}
	}
	if len(chave) >= 23 {
		return []string{chave[9:23]} // a inscrição do emitente está na chave
	}
	return nil
}

func (g *Governo) distribuir(w http.ResponseWriter, r *http.Request) {
	nsu, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/contribuintes/DFe/"), 10, 64)
	if err != nil || nsu < 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	doCertificado := ""
	if len(r.TLS.PeerCertificates) > 0 {
		cn := r.TLS.PeerCertificates[0].Subject.CommonName
		if i := strings.LastIndex(cn, ":"); i >= 0 {
			doCertificado = documento.Limpar(cn[i+1:])
		}
	}
	ator := documento.Limpar(r.URL.Query().Get("cnpjConsulta"))
	if ator == "" {
		// Como o ADN desde 03/11/2026: sem cnpjConsulta, recusa sem dizer o motivo.
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"TipoConsulta": "InscricaoCertificado", "StatusProcessamento": "REJEICAO",
			"LoteDFe": []any{}, "Alertas": []any{}, "Erros": []any{}, "TipoAmbiente": "PRODUCAO"})
		return
	}
	lote := r.URL.Query().Get("lote") != "false"

	g.mu.Lock()
	defer g.mu.Unlock()
	g.consultasDFe++
	if g.falharDFe > 0 {
		g.falharDFe--
		http.Error(w, "indisponível", http.StatusServiceUnavailable)
		return
	}
	if ator != doCertificado && g.recusarProcuracao && (len(ator) < 8 || len(doCertificado) < 8 || ator[:8] != doCertificado[:8]) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"StatusProcessamento": "REJEICAO", "TipoConsulta": "InscricaoCertificado",
			"Erros": []map[string]string{{"Codigo": "E2245", "Descricao": fmt.Sprintf("Não há procuração da inscrição %s para a inscrição %s.", ator, doCertificado)}}})
		return
	}
	if len(ator) == 14 && !g.semInventar && !g.inventadas[ator] {
		g.inventadas[ator] = true
		g.inventarRecebidas(ator)
	}
	var itens []map[string]any
	for _, d := range g.dfe {
		if !contem(d.atores, ator) || (lote && d.nsu <= nsu) || (!lote && d.nsu != nsu) {
			continue
		}
		item := map[string]any{"NSU": d.nsu, "ChaveAcesso": d.chave, "TipoDocumento": d.tipo,
			"ArquivoXml": comprimir(d.xml), "DataHoraGeracao": d.gerado.Format(time.RFC3339)}
		if d.tipoEvento != "" {
			item["TipoEvento"] = d.tipoEvento
		}
		itens = append(itens, item)
		if len(itens) == 50 {
			break
		}
	}
	if len(itens) == 0 {
		codigo := "E2220"
		if !lote {
			codigo = "E2230"
		}
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"StatusProcessamento": "NENHUM_DOCUMENTO_LOCALIZADO",
			"Erros": []map[string]string{{"Codigo": codigo, "Descricao": "Nenhum documento localizado"}}})
		return
	}
	tipoConsulta := "InscricaoCertificado"
	if ator != doCertificado {
		tipoConsulta = "Procuracao"
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"StatusProcessamento": "DOCUMENTOS_LOCALIZADOS",
		"TipoConsulta": tipoConsulta, "LoteDFe": itens})
}

func contem(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// notaInventada descreve uma nota que o simulador inventa para um CNPJ.
type notaInventada struct {
	prestador, razao string
	tomador, nome    string
	serie            int
	numero           int64
	valor            dps.Centavos
	diasAtras        int
	descricao        string
	cancelar         bool
}

// inventarRecebidas cria as notas de exemplo do CNPJ (com g.mu travado).
func (g *Governo) inventarRecebidas(cnpj string) {
	agora := time.Now().In(dps.FusoBrasilia)
	fornecedor := cnpjComDV("274159020001")
	if fornecedor == cnpj {
		fornecedor = cnpjComDV("274159030001")
	}
	contador := cnpjComDV("358046710001")
	if contador == cnpj {
		contador = cnpjComDV("358046720001")
	}
	notas := []notaInventada{
		{prestador: fornecedor, razao: "Produtos de Beleza Exemplo (simulado)", tomador: cnpj, nome: "Cliente do escritório",
			serie: 1, numero: 501, valor: 350_00, diasAtras: 3, descricao: "Manutenção dos equipamentos (simulado)"},
		{prestador: contador, razao: "Consultoria Exemplo (simulado)", tomador: cnpj, nome: "Cliente do escritório",
			serie: 1, numero: 77, valor: 480_00, diasAtras: 35, descricao: "Consultoria administrativa (simulado)"},
		{prestador: fornecedor, razao: "Produtos de Beleza Exemplo (simulado)", tomador: cnpj, nome: "Cliente do escritório",
			serie: 1, numero: 502, valor: 99_90, diasAtras: 2, descricao: "Visita técnica (simulado)", cancelar: true},
		// O próprio cliente como prestador, numa série que o Notefy não usa:
		// aparece como "emitida fora do Notefy".
		{prestador: cnpj, razao: "Cliente do escritório (simulado)", tomador: "52998224725", nome: "Cliente de balcão (simulado)",
			serie: 900, numero: 1, valor: 120_00, diasAtras: 1, descricao: "Serviço emitido no portal do governo (simulado)"},
	}
	for _, n := range notas {
		comp := agora.AddDate(0, 0, -n.diasAtras)
		m, err := dps.Montar(dps.DPS{
			Ambiente: ambiente.ProducaoRestrita, Emissao: comp, VersaoAplicativo: "SIMULADOR", Serie: n.serie, Numero: n.numero,
			Competencia: comp, MunicipioEmissor: "3513801",
			Prestador: dps.Prestador{CNPJ: n.prestador, Regime: dps.MEI},
			Tomador:   &dps.Tomador{Documento: n.tomador, Nome: n.nome},
			Servico:   dps.Servico{CodigoTributacaoNacional: "060101", CodigoNBS: "126011100", Descricao: n.descricao, MunicipioPrestacao: "3513801"},
			Valor:     n.valor,
		})
		if err != nil {
			continue
		}
		chave := ChaveDe(m.ID)
		x, err := nfseSimulada(m.XML, chave, n.razao, comp)
		if err != nil {
			continue
		}
		g.NFSes[chave] = x
		g.registrarDFe(chave, "NFSE", "", x, n.prestador, n.tomador)
		if n.cancelar {
			g.Eventos[chave+"101101"] = nil
			g.registrarDFe(chave, "EVENTO", "101101", eventoSimulado(chave, "101101"), n.prestador, n.tomador)
		}
	}
}

// eventoSimulado: o XML do evento como o ADN distribui (forma resumida).
func eventoSimulado(chave, tipo string) []byte {
	desc := "Cancelamento de NFS-e"
	if tipo == eventoCancelamentoSubstituicao {
		desc = "Cancelamento de NFS-e por Substituição"
	}
	return []byte(`<?xml version="1.0" encoding="UTF-8"?><evento xmlns="http://www.sped.fazenda.gov.br/nfse" versao="1.01">` +
		`<infEvento Id="EVT` + chave + tipo + `001"><verAplic>SIMULADOR</verAplic><ambGer>2</ambGer><nSeqEvento>1</nSeqEvento>` +
		`<dhProc>` + time.Now().In(dps.FusoBrasilia).Format("2006-01-02T15:04:05-07:00") + `</dhProc><nDFe>1</nDFe>` +
		`<pedRegEvento versao="1.01"><infPedReg Id="PRE` + chave + tipo + `001"><tpAmb>2</tpAmb><verAplic>SIMULADOR</verAplic>` +
		`<chNFSe>` + chave + `</chNFSe><nPedRegEvento>1</nPedRegEvento><e` + tipo + `><xDesc>` + desc + `</xDesc>` +
		`<cMotivo>1</cMotivo><xMotivo>Simulado</xMotivo></e` + tipo + `></infPedReg></pedRegEvento></infEvento></evento>`)
}

// cnpjComDV completa os 12 primeiros dígitos com os dígitos verificadores.
func cnpjComDV(base string) string {
	dv := func(s string) byte {
		soma, peso := 0, 2
		for i := len(s) - 1; i >= 0; i-- {
			soma += int(s[i]-'0') * peso
			peso++
			if peso > 9 {
				peso = 2
			}
		}
		if r := soma % 11; r >= 2 {
			return byte('0' + 11 - r)
		}
		return '0'
	}
	b := base + string(dv(base))
	return b + string(dv(b))
}
