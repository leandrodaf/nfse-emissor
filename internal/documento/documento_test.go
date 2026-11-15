package documento

import (
	"errors"
	"testing"
)

func TestNormalizarCNPJ(t *testing.T) {
	casos := []struct {
		nome, entrada, saida string
		erro                 error
	}{
		{"numérico com pontuação", "11.222.333/0001-81", "11222333000181", nil},
		{"numérico limpo", "11222333000181", "11222333000181", nil},
		// Exemplo oficial da Receita Federal para o CNPJ alfanumérico.
		{"alfanumérico", "12.ABC.345/01DE-35", "12ABC34501DE35", nil},
		{"alfanumérico minúsculo", "12abc34501de35", "12ABC34501DE35", nil},
		{"dv errado", "11222333000182", "", ErrCNPJDV},
		{"dv com letra", "12ABC34501DE3A", "", ErrCNPJDV},
		{"curto", "1122233300018", "", ErrCNPJTamanho},
		{"repetido", "11111111111111", "", ErrCNPJDV},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got, err := NormalizarCNPJ(c.entrada)
			if !errors.Is(err, c.erro) {
				t.Fatalf("erro = %v, esperado %v", err, c.erro)
			}
			if got != c.saida {
				t.Fatalf("saída = %q, esperado %q", got, c.saida)
			}
		})
	}
}

func TestNormalizarCPF(t *testing.T) {
	casos := []struct {
		nome, entrada, saida string
		erro                 error
	}{
		{"válido com pontuação", "529.982.247-25", "52998224725", nil},
		{"válido limpo", "52998224725", "52998224725", nil},
		{"dv errado", "52998224726", "", ErrCPFDV},
		{"repetido", "000.000.000-00", "", ErrCPFDV},
		{"curto", "5299822472", "", ErrCPFTamanho},
		{"com letra", "5299822472A", "", ErrCPFTamanho},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got, err := NormalizarCPF(c.entrada)
			if !errors.Is(err, c.erro) {
				t.Fatalf("erro = %v, esperado %v", err, c.erro)
			}
			if got != c.saida {
				t.Fatalf("saída = %q, esperado %q", got, c.saida)
			}
		})
	}
}
