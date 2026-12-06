package aplicacao

import "github.com/leandrodaf/nfse-emissor/internal/acesso"

// permissaoDoMetodo classifica TODO método de App exposto à tela.
//
//   - livre (""): funciona com o app bloqueado (destravar, restaurar, estado);
//   - acesso.Ver: qualquer pessoa que entrou (o cofre só abre com alguém na
//     sessão, e pronto() exige o cofre aberto);
//   - outra permissão: o método começa com a.exigir(permissão).
//
// O teste TestTodoMetodoTemPermissao lê o código-fonte e falha se um método
// novo não estiver aqui ou se a permissão da tabela não for a que o método
// confere. Ao criar um método exposto, inclua-o aqui.
var permissaoDoMetodo = map[string]acesso.Permissao{
	// Destravar, estado e restauração (app bloqueado).
	"Estado":                   "",
	"TamanhoMinimoSenhaMestra": "",
	"CriarCofre":               "",
	"AbrirCofre":               "",
	"Entrar":                   "",
	"Bloquear":                 "",
	"DestravarComTouchID":      "",
	"LerBackup":                "",
	"RestaurarBackup":          "",
	"RestaurarDoGoogle":        "",
	"Conexao":                  "",
	"Opcoes":                   "",
	"FaixaAmbiente":            "",
	"AssistenteDeEmail":        "",
	// Cópias no Drive: livre com o app bloqueado (restaurar num computador
	// novo); com o app aberto, exige Configurar (no método).
	"CopiasNoGoogle": "",

	// Própria pessoa / dono.
	"TrocarMinhaSenha":  acesso.Ver,
	"TrocarSenhaMestra": acesso.Ver, // + exigirDono
	"AtivarTouchID":     acesso.Ver, // + exigirDono
	"DesativarTouchID":  acesso.Ver, // + exigirDono

	// Consultas.
	"AvisosDoDia":            acesso.Ver,
	"Configuracoes":          acesso.Ver,
	"StatusBackup":           acesso.Ver,
	"Backup":                 acesso.Ver,
	"PrimeirosPassos":        acesso.Ver,
	"Historico":              acesso.Ver,
	"DetalheDaNota":          acesso.Ver,
	"SalvarPDF":              acesso.Ver,
	"VerPDF":                 acesso.Ver,
	"SalvarXML":              acesso.Ver,
	"ExportarPlanilha":       acesso.Ver,
	"ExportarXMLs":           acesso.Ver,
	"PreviaDaNota":           acesso.Ver,
	"Assistente":             acesso.Ver,
	"PedidosDoAssistente":    acesso.Ver,
	"SugerirIBSCBS":          acesso.Ver,
	"SimularPlano":           acesso.Ver,
	"ModelosEmail":           acesso.Ver,
	"EmailsDoCliente":        acesso.Ver,
	"EmailsPendentes":        acesso.Ver,
	"VerEmail":               acesso.Ver,
	"ListarClientes":         acesso.Ver,
	"NovoCliente":            acesso.Ver,
	"ObterCliente":           acesso.Ver,
	"TestarConexao":          acesso.Ver,
	"ProfissionaisDoCliente": acesso.Ver,
	"ContaGoogle":            acesso.Ver,
	"SituacaoDaFila":         acesso.Ver,
	"Lancamento":             acesso.Ver,
	"Revisao":                acesso.Ver,
	"ResultadoLote":          acesso.Ver,
	"Cabecalho":              acesso.Ver,
	"Envios":                 acesso.Ver,
	"ModeloCSV":              acesso.Ver,
	"BaixarLote":             acesso.Ver,
	"Recorrentes":            acesso.Ver,
	"EstimativaDAS":          acesso.Ver,
	"SugerirDoCertificado":   acesso.Certificados,
	"HonorarioDoCliente":     acesso.Honorarios,
	"Honorarios":             acesso.Honorarios,
	"VerDemonstrativo":       acesso.Honorarios,
	"SalvarDemonstrativo":    acesso.Honorarios,
	"PlanoPadrao":            acesso.Honorarios,
	"EscolherPastaBackup":    acesso.Configurar,
	"Equipe":                 acesso.Equipe,
	// Notas recebidas e procuração (consultas e "Buscar agora").
	"CertificadoDoEscritorio": acesso.Ver,
	"AcessoAoGoverno":         acesso.Ver,
	"NotasRecebidas":          acesso.Ver,
	"BuscarNotasRecebidas":    acesso.Ver,
	"VerPDFRecebida":          acesso.Ver,
	"SalvarPDFRecebida":       acesso.Ver,
	"SalvarXMLRecebida":       acesso.Ver,
	"ExportarRecebidas":       acesso.Ver,

	// Exportação para a contabilidade (só lê).
	"ExportacaoContabil":        acesso.Ver,
	"ExportarParaContabilidade": acesso.Ver,
	// Página do cliente (HTML com as notas do ano; só lê).
	"OpcoesPaginaDoCliente": acesso.Ver,
	"PaginaDoCliente":       acesso.Ver,

	// Lançar.
	"SalvarNota":          acesso.Lancar,
	"RemoverNota":         acesso.Lancar,
	"ColarDoExcel":        acesso.Lancar,
	"PreverImportacao":    acesso.Lancar,
	"ConfirmarImportacao": acesso.Lancar,
	"ResponderPergunta":   acesso.Lancar,
	// Notas recorrentes: gerar só cria rascunhos.
	"GerarRecorrentes":      acesso.Lancar,
	"GerarRecorrenteDeNovo": acesso.Lancar,

	// Emitir.
	"Emitir":         acesso.Emitir,
	"VoltarParaFila": acesso.Emitir,
	"TirarDaFila":    acesso.Emitir,
	"PausarFila":     acesso.Emitir,
	"RetomarFila":    acesso.Emitir,
	"TentarAgora":    acesso.Emitir,
	"DecidirPedido":  acesso.Emitir,

	// Cancelar.
	"CancelarNota":            acesso.Cancelar,
	"CancelarNotaConfirmando": acesso.Cancelar,
	// Substituir: cria o rascunho da substituta; quando ela é emitida, o
	// governo cancela a original (por isso a mesma permissão do cancelamento).
	"SubstituirNota": acesso.Cancelar,

	// Cadastro de clientes.
	"SalvarCliente":       acesso.Clientes,
	"SalvarServico":       acesso.Clientes,
	"RemoverServico":      acesso.Clientes,
	"SalvarProfissional":  acesso.Clientes,
	"RemoverProfissional": acesso.Clientes,
	// Modelos de notas recorrentes.
	"SalvarModeloRecorrente":  acesso.Clientes,
	"PausarModeloRecorrente":  acesso.Clientes,
	"RemoverModeloRecorrente": acesso.Clientes,
	"DefinirGerarSozinho":     acesso.Clientes,

	// Certificados e ambiente.
	"ImportarCertificado": acesso.Certificados,
	"MudarAmbiente":       acesso.Certificados,
	// Certificado do escritório e procuração.
	"ImportarCertificadoEscritorio": acesso.Certificados,
	"RemoverCertificadoEscritorio":  acesso.Certificados,
	"SalvarAcessoAoGoverno":         acesso.Certificados,

	// Honorários.
	"SalvarPlano":          acesso.Honorarios,
	"RemoverPlano":         acesso.Honorarios,
	"FecharMes":            acesso.Honorarios,
	"MudarStatusHonorario": acesso.Honorarios,
	"SalvarPlanoPadrao":    acesso.Honorarios,
	"RemoverPlanoPadrao":   acesso.Honorarios,

	// Comunicação.
	"SalvarModeloEmail":       acesso.Comunicacao,
	"SalvarPreferenciasEmail": acesso.Comunicacao,
	"EnviarEmail":             acesso.Comunicacao,
	"ReenviarEmail":           acesso.Comunicacao,
	"DescartarEmail":          acesso.Comunicacao,
	"EnviarPDFAoTomador":      acesso.Comunicacao,

	// Configurações do escritório.
	"ConectarAssistente":       acesso.Configurar,
	"DesconectarAssistente":    acesso.Configurar,
	"SalvarAssistente":         acesso.Configurar,
	"DesconectarAssistentes":   acesso.Configurar,
	"SalvarEmail":              acesso.Configurar,
	"ConfigurarEmailRapido":    acesso.Configurar,
	"TestarEmail":              acesso.Configurar,
	"ConfigurarBackup":         acesso.Configurar,
	"FazerBackupAgora":         acesso.Configurar,
	"ConcluirPrimeirosPassos":  acesso.Configurar,
	"UsarEsteComputador":       acesso.Configurar,
	"DesconectarGoogle":        acesso.Configurar,
	"EntrarComGoogle":          acesso.Configurar,
	"DefinirEnviosSimultaneos": acesso.Configurar,

	// Equipe.
	"SalvarPessoa":         acesso.Equipe,
	"RedefinirSenhaPessoa": acesso.Equipe,
}
