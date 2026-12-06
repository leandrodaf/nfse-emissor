package documento

import "testing"

func TestMascararCPF(t *testing.T) {
	casos := map[string]string{
		"529.982.247-25":     "529.***.***-25",
		"52998224725":        "529.***.***-25",
		"11.222.333/0001-81": "11.222.333/0001-81", // CNPJ não é mascarado
		"11222333000181":     "11222333000181",
		"12.ABC.345/01DE-35": "12.ABC.345/01DE-35",
		"":                   "",
		"não sei":            "não sei",
	}
	for entrada, saida := range casos {
		if got := MascararCPF(entrada); got != saida {
			t.Errorf("MascararCPF(%q) = %q, esperado %q", entrada, got, saida)
		}
	}
}

func TestMascararCPFsNoTexto(t *testing.T) {
	casos := map[string]string{
		"Maria Souza · 529.982.247-25":                "Maria Souza · 529.***.***-25",
		"529.982.247-25":                              "529.***.***-25",
		"Ana 529.982.247-25 e João 111.444.777-35.":   "Ana 529.***.***-25 e João 111.***.***-35.",
		"Salão da Ana · 11.222.333/0001-81":           "Salão da Ana · 11.222.333/0001-81",
		"Não identificado":                            "Não identificado",
		"529.982.247-25 111.444.777-35":               "529.***.***-25 111.***.***-35",
		"código 1529.982.247-251 não é CPF formatado": "código 1529.982.247-251 não é CPF formatado",
	}
	for entrada, saida := range casos {
		if got := MascararCPFsNoTexto(entrada); got != saida {
			t.Errorf("MascararCPFsNoTexto(%q) = %q, esperado %q", entrada, got, saida)
		}
	}
}

func TestMascararEmail(t *testing.T) {
	casos := map[string]string{
		"maria@exemplo.com":                  "m***@exemplo.com",
		"m@exemplo.com.br":                   "m***@exemplo.com.br",
		"ana@example.com, joao.silva@ab.org": "a***@example.com, j***@ab.org",
		"":                                   "",
		"sem e-mail":                         "sem e-mail",
	}
	for entrada, saida := range casos {
		if got := MascararEmail(entrada); got != saida {
			t.Errorf("MascararEmail(%q) = %q, esperado %q", entrada, got, saida)
		}
	}
}
