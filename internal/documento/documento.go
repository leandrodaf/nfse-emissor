// Package documento valida, normaliza e mascara CPF e CNPJ (e mascara e-mail).
//
// O CNPJ já aceita o formato alfanumérico (IN RFB 2.229/2024), que o esquema
// XSD da produção restrita (v1.01-20261020) passou a aceitar: 12 posições
// de letras maiúsculas ou dígitos e 2 dígitos verificadores numéricos.
package documento

import (
	"errors"
	"strings"
)

// Erros de validação, em português, para mostrar ao usuário.
var (
	ErrCNPJTamanho = errors.New("CNPJ deve ter 14 caracteres")
	ErrCNPJDV      = errors.New("CNPJ com dígito verificador inválido")
	ErrCPFTamanho  = errors.New("CPF deve ter 11 dígitos")
	ErrCPFDV       = errors.New("CPF com dígito verificador inválido")
)

// Limpar remove pontuação comum (. / - e espaços) e passa letras para maiúsculas.
func Limpar(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch {
		case r >= '0' && r <= '9', r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		}
	}
	return b.String()
}

// NormalizarCNPJ limpa a pontuação e valida o CNPJ (numérico ou alfanumérico).
func NormalizarCNPJ(s string) (string, error) {
	c := Limpar(s)
	if len(c) != 14 {
		return "", ErrCNPJTamanho
	}
	for i := 12; i < 14; i++ {
		if c[i] < '0' || c[i] > '9' {
			return "", ErrCNPJDV
		}
	}
	if todosIguais(c) {
		return "", ErrCNPJDV
	}
	dv1 := dvCNPJ(c[:12])
	dv2 := dvCNPJ(c[:12] + string(rune('0'+dv1)))
	if int(c[12]-'0') != dv1 || int(c[13]-'0') != dv2 {
		return "", ErrCNPJDV
	}
	return c, nil
}

// dvCNPJ calcula um dígito verificador do CNPJ. Cada caractere vale o seu
// código ASCII menos 48, o que mantém o cálculo antigo para dígitos e
// estende para letras (A = 17, B = 18, ...).
func dvCNPJ(base string) int {
	soma := 0
	peso := 2
	for i := len(base) - 1; i >= 0; i-- {
		soma += int(base[i]-'0') * peso
		peso++
		if peso > 9 {
			peso = 2
		}
	}
	resto := soma % 11
	if resto < 2 {
		return 0
	}
	return 11 - resto
}

// NormalizarCPF limpa a pontuação e valida o CPF.
func NormalizarCPF(s string) (string, error) {
	c := Limpar(s)
	if len(c) != 11 {
		return "", ErrCPFTamanho
	}
	for i := range c {
		if c[i] < '0' || c[i] > '9' {
			return "", ErrCPFTamanho
		}
	}
	if todosIguais(c) {
		return "", ErrCPFDV
	}
	for n := 9; n <= 10; n++ {
		soma := 0
		for i := 0; i < n; i++ {
			soma += int(c[i]-'0') * (n + 1 - i)
		}
		dv := (soma * 10) % 11
		if dv == 10 {
			dv = 0
		}
		if int(c[n]-'0') != dv {
			return "", ErrCPFDV
		}
	}
	return c, nil
}

func todosIguais(s string) bool {
	for i := 1; i < len(s); i++ {
		if s[i] != s[0] {
			return false
		}
	}
	return true
}
