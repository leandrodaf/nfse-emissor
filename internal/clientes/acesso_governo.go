package clientes

// Como o Notefy fala com o governo em nome do cliente.
//
// Desde 01/11/2026 o Sistema Nacional aceita a procuração eletrônica da
// Receita Federal (serviço "NFS-e"), inclusive nas APIs de emissão e de
// distribuição: o escritório usa o próprio certificado e o cliente outorga a
// procuração no e-CAC. A distribuição por procuração está no manual do ADN
// (v1.1, parâmetro cnpjConsulta); a emissão por procuração ainda não tem
// detalhe público de como a DPS assinada pelo procurador é conferida, por isso
// ela só liga com uma opção à parte, marcada como "em teste".

// ModoAcesso diz qual certificado abre a conexão com o governo.
type ModoAcesso string

const (
	// AcessoProprio: o certificado A1 do próprio cliente (como sempre foi).
	AcessoProprio ModoAcesso = "proprio"
	// AcessoProcuracao: o certificado do escritório, com procuração eletrônica do cliente.
	AcessoProcuracao ModoAcesso = "procuracao"
)

// AcessoGoverno é a escolha do cliente. O zero vale como AcessoProprio.
type AcessoGoverno struct {
	Modo ModoAcesso
	// EmitirPorProcuracao: emissão e cancelamento também pelo certificado do
	// escritório (em teste). Só vale com Modo = AcessoProcuracao.
	EmitirPorProcuracao bool
}

// Normalizar valida a escolha e desliga o que não se aplica.
func (a *AcessoGoverno) Normalizar() ErrosCampo {
	if a.Modo == "" {
		a.Modo = AcessoProprio
	}
	switch a.Modo {
	case AcessoProprio:
		a.EmitirPorProcuracao = false
	case AcessoProcuracao:
	default:
		return ErrosCampo{"modo": "escolha o certificado do cliente ou a procuração para o escritório"}
	}
	return nil
}

// ProcuracaoNaDistribuicao: as notas recebidas vêm pelo certificado do escritório.
func (a AcessoGoverno) ProcuracaoNaDistribuicao() bool { return a.Modo == AcessoProcuracao }

// ProcuracaoNaEmissao: emitir e cancelar com o certificado do escritório (em teste).
func (a AcessoGoverno) ProcuracaoNaEmissao() bool {
	return a.Modo == AcessoProcuracao && a.EmitirPorProcuracao
}
