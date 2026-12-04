package rtc

import "time"

// Início da obrigatoriedade do IBS/CBS na NFS-e para os optantes do Simples
// Nacional, pela data do fato gerador (na NFS-e, a competência): Ato Conjunto
// RFB/CGIBS nº 4/2026, art. 1º, § 1º, na redação do Ato Conjunto RFB/CGIBS
// nº 7/2026 (DOU de 13/11/2026).
var (
	// SimplesObrigatorioGeral: alíneas "d" a "h" do inciso III (serviços da
	// LC 116 em geral, bens imateriais, condomínios, locações e demais).
	SimplesObrigatorioGeral = time.Date(2027, 1, 1, 0, 0, 0, 0, fuso)
	// SimplesObrigatorioDemais: demais hipóteses, entre elas os subitens
	// 1.03, 1.05, 1.09 e 16.01 da LC 116 e as plataformas digitais.
	SimplesObrigatorioDemais = time.Date(2027, 3, 1, 0, 0, 0, 0, fuso)
)

// subitensDeMarco: subitens da LC 116 das alíneas "b" e "c" do inciso III
// (TI e streaming; transporte coletivo municipal), que ficam para março.
var subitensDeMarco = map[string]bool{"0103": true, "0105": true, "0109": true, "1601": true}

// ObrigatorioSimplesDesde diz a partir de que competência a NFS-e do optante
// do Simples Nacional (MEI ou ME/EPP) com este cTribNac precisa trazer o
// grupo IBS/CBS. Os serviços de plataformas digitais (alínea "a") não se
// distinguem pelo código e ficam na data geral.
func ObrigatorioSimplesDesde(cTribNac string) time.Time {
	if len(cTribNac) >= 4 && subitensDeMarco[cTribNac[:4]] {
		return SimplesObrigatorioDemais
	}
	return SimplesObrigatorioGeral
}
