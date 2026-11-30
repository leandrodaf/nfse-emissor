package simulador

import (
	"fmt"
	"strings"
	"time"

	"github.com/beevik/etree"

	"github.com/leandrodaf/nfse-emissor/internal/danfse"
)

// nfseSimulada monta, para a DPS recebida, uma NFS-e no formato da Sefin
// (raiz NFSe/infNFSe com a DPS assinada dentro), para que o app trate a nota
// do simulador como trata uma de verdade: guardar, exportar e gerar o DANFSe.
//
// Valores e textos que a Sefin tira do cadastro (nome, endereço) vêm do
// certificado do cliente ou ficam com marcadores "(simulado)". A NFS-e
// simulada não é assinada: nada fora do app deve aceitá-la.
func nfseSimulada(dpsXML []byte, chave, razao string, agora time.Time) ([]byte, error) {
	dpsDoc := etree.NewDocument()
	if err := dpsDoc.ReadFromBytes(dpsXML); err != nil {
		return nil, err
	}
	dps := dpsDoc.Root()
	inf := dps.FindElement("./infDPS")
	if inf == nil {
		return nil, fmt.Errorf("DPS sem infDPS")
	}
	texto := func(caminho string) string {
		if e := inf.FindElement(caminho); e != nil {
			return strings.TrimSpace(e.Text())
		}
		return ""
	}
	if razao == "" {
		razao = "PRESTADOR (SIMULADO)"
	}
	cMun := texto("./cLocEmi")
	vServ := texto("./valores/vServPrest/vServ")

	doc := etree.NewDocument()
	doc.CreateProcInst("xml", `version="1.0" encoding="UTF-8"`)
	nfse := doc.CreateElement("NFSe")
	nfse.CreateAttr("xmlns", "http://www.sped.fazenda.gov.br/nfse")
	nfse.CreateAttr("versao", "1.01")
	infN := nfse.CreateElement("infNFSe")
	infN.CreateAttr("Id", "NFS"+chave)

	add := func(pai *etree.Element, nome, valor string) {
		pai.CreateElement(nome).SetText(valor)
	}
	// Ordem dos elementos = TCInfNFSe do XSD.
	add(infN, "xLocEmi", nomeMunicipio(cMun))
	add(infN, "xLocPrestacao", nomeMunicipio(texto("./serv/locPrest/cLocPrestacao")))
	add(infN, "nNFSe", strings.TrimLeft(chave[23:36], "0"))
	add(infN, "cLocIncid", cMun)
	add(infN, "xLocIncid", nomeMunicipio(cMun))
	add(infN, "xTribNac", "Código de tributação nacional "+texto("./serv/cServ/cTribNac")+" (simulado)")
	add(infN, "verAplic", "SIMULADOR")
	add(infN, "ambGer", "2")
	add(infN, "tpEmis", "1")
	add(infN, "cStat", "100")
	add(infN, "dhProc", agora.In(time.FixedZone("BRT", -3*3600)).Format("2006-01-02T15:04:05-07:00"))
	add(infN, "nDFSe", strings.TrimLeft(chave[23:36], "0"))

	emit := infN.CreateElement("emit")
	add(emit, "CNPJ", texto("./prest/CNPJ"))
	if im := texto("./prest/IM"); im != "" {
		add(emit, "IM", im)
	}
	add(emit, "xNome", razao)
	end := emit.CreateElement("enderNac")
	add(end, "xLgr", "Endereço do cadastro (simulado)")
	add(end, "nro", "S/N")
	add(end, "xBairro", "Centro")
	add(end, "cMun", cMun)
	add(end, "UF", ufDoMunicipio(cMun))
	add(end, "CEP", "00000000")

	val := infN.CreateElement("valores")
	add(val, "vLiq", vServ)

	infN.AddChild(dps.Copy())

	// Sem reindentar: espaços novos dentro da DPS quebrariam a assinatura dela.
	return doc.WriteToBytes()
}

// razaoDoCertificado tira a razão social do CN do e-CNPJ ("RAZÃO:CNPJ").
func razaoDoCertificado(cn string) string {
	if i := strings.LastIndex(cn, ":"); i > 0 {
		return strings.TrimSpace(cn[:i])
	}
	return strings.TrimSpace(cn)
}

// nomeMunicipio vem do catálogo oficial do IBGE (o mesmo do DANFSe).
func nomeMunicipio(cMun string) string {
	if nome, _, ok := danfse.Municipio(cMun); ok {
		return nome
	}
	return "Município " + cMun
}

// ufDoMunicipio: pelo catálogo; sem ele, os dois primeiros dígitos do código
// IBGE são o da UF.
func ufDoMunicipio(cMun string) string {
	if _, uf, ok := danfse.Municipio(cMun); ok && uf != "" {
		return uf
	}
	ufs := map[string]string{"11": "RO", "12": "AC", "13": "AM", "14": "RR", "15": "PA", "16": "AP", "17": "TO",
		"21": "MA", "22": "PI", "23": "CE", "24": "RN", "25": "PB", "26": "PE", "27": "AL", "28": "SE", "29": "BA",
		"31": "MG", "32": "ES", "33": "RJ", "35": "SP", "41": "PR", "42": "SC", "43": "RS",
		"50": "MS", "51": "MT", "52": "GO", "53": "DF"}
	if len(cMun) >= 2 {
		if uf, ok := ufs[cMun[:2]]; ok {
			return uf
		}
	}
	return "SP"
}
