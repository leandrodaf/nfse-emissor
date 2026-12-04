//go:build darwin && loja && cgo

package cofre

// Chaves do macOS pela API nativa (Security.framework), para a edição da
// loja: dentro do App Sandbox o go-keyring (que chama /usr/bin/security) não
// é confiável. Cada valor é uma "senha genérica" (kSecClassGenericPassword)
// com serviço + conta, como o go-keyring grava.
//
// Usa as Chaves com proteção de dados (kSecUseDataProtectionKeychain, macOS
// 10.15 ou mais novo, o mínimo da edição da loja): os itens ficam no grupo
// do próprio app (application-identifier do perfil de provisionamento), sem
// janela pedindo a senha do Mac e separados dos itens que a versão de fora
// da loja (.dmg) gravou pelo /usr/bin/security. Só abre depois do primeiro desbloqueio do
// Mac e não vai para outro computador (…ThisDeviceOnly): copiar o banco para
// outro Mac continua não abrindo nada.

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <stdlib.h>
#include <string.h>
#include <CoreFoundation/CoreFoundation.h>
#include <Security/Security.h>

// A edição da loja exige macOS 10.15 (LSMinimumSystemVersion no
// scripts/empacotar-mac-app-store.sh): kSecUseDataProtectionKeychain existe.
#pragma clang diagnostic ignored "-Wunguarded-availability-new"
#pragma clang diagnostic ignored "-Wunguarded-availability"

// nfConsulta monta a busca do item (classe, serviço e conta). NULL se o
// serviço ou a conta não forem UTF-8 (nunca buscar sem os dois: apagaria
// itens de outros serviços).
static CFMutableDictionaryRef nfConsulta(const char *servico, const char *conta) {
	CFStringRef s = CFStringCreateWithCString(kCFAllocatorDefault, servico, kCFStringEncodingUTF8);
	CFStringRef c = CFStringCreateWithCString(kCFAllocatorDefault, conta, kCFStringEncodingUTF8);
	if (s == NULL || c == NULL) {
		if (s != NULL) CFRelease(s);
		if (c != NULL) CFRelease(c);
		return NULL;
	}
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(kCFAllocatorDefault, 0,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(q, kSecAttrService, s);
	CFDictionarySetValue(q, kSecAttrAccount, c);
	CFRelease(s);
	CFRelease(c);
	CFDictionarySetValue(q, kSecUseDataProtectionKeychain, kCFBooleanTrue);
	return q;
}

static OSStatus nfLer(const char *servico, const char *conta, void **dado, CFIndex *tamanho) {
	*dado = NULL;
	*tamanho = 0;
	CFMutableDictionaryRef q = nfConsulta(servico, conta);
	if (q == NULL) return errSecParam;
	CFDictionarySetValue(q, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef r = NULL;
	OSStatus st = SecItemCopyMatching(q, &r);
	CFRelease(q);
	if (st != errSecSuccess) return st;
	if (r == NULL || CFGetTypeID(r) != CFDataGetTypeID()) {
		if (r != NULL) CFRelease(r);
		return errSecDecode;
	}
	CFIndex n = CFDataGetLength((CFDataRef)r);
	void *b = malloc(n > 0 ? (size_t)n : 1);
	if (b == NULL) {
		CFRelease(r);
		return errSecAllocate;
	}
	if (n > 0) memcpy(b, CFDataGetBytePtr((CFDataRef)r), (size_t)n);
	CFRelease(r);
	*dado = b;
	*tamanho = n;
	return errSecSuccess;
}

static OSStatus nfGravar(const char *servico, const char *conta, const void *valor, CFIndex tamanho) {
	CFMutableDictionaryRef q = nfConsulta(servico, conta);
	if (q == NULL) return errSecParam;
	CFDataRef d = CFDataCreate(kCFAllocatorDefault, (const UInt8 *)valor, tamanho);
	if (d == NULL) {
		CFRelease(q);
		return errSecAllocate;
	}
	CFMutableDictionaryRef mudar = CFDictionaryCreateMutable(kCFAllocatorDefault, 0,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDictionarySetValue(mudar, kSecValueData, d);
	OSStatus st = SecItemUpdate(q, mudar);
	CFRelease(mudar);
	if (st == errSecItemNotFound) {
		CFDictionarySetValue(q, kSecValueData, d);
		CFDictionarySetValue(q, kSecAttrAccessible, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly);
		st = SecItemAdd(q, NULL);
	}
	CFRelease(d);
	CFRelease(q);
	return st;
}

static OSStatus nfApagar(const char *servico, const char *conta) {
	CFMutableDictionaryRef q = nfConsulta(servico, conta);
	if (q == NULL) return errSecParam;
	OSStatus st = SecItemDelete(q);
	CFRelease(q);
	return st;
}

// nfLiberar zera e libera a cópia do segredo.
static void nfLiberar(void *p, CFIndex n) {
	if (p == NULL) return;
	if (n > 0) memset(p, 0, (size_t)n);
	free(p);
}

// nfMensagem: texto do erro em UTF-8 (liberar com free); NULL se não houver.
static char *nfMensagem(OSStatus st) {
	CFStringRef m = SecCopyErrorMessageString(st, NULL);
	if (m == NULL) return NULL;
	CFIndex max = CFStringGetMaximumSizeForEncoding(CFStringGetLength(m), kCFStringEncodingUTF8) + 1;
	char *b = malloc((size_t)max);
	if (b != NULL && !CFStringGetCString(m, b, max, kCFStringEncodingUTF8)) {
		free(b);
		b = NULL;
	}
	CFRelease(m);
	return b;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

// Códigos do Security.framework (SecBase.h).
const (
	errSecSucesso           = 0
	errSecItemNaoEncontrado = -25300 // errSecItemNotFound
	errSecFaltaEntitlement  = -34018 // errSecMissingEntitlement
	errSecInteracaoProibida = -25308 // errSecInteractionNotAllowed
)

// cofreDoSistemaPadrao: no macOS da edição da loja, as Chaves nativas.
func cofreDoSistemaPadrao() CofreDoSistema { return keychainNativo{} }

// keychainNativo implementa CofreDoSistema com SecItem*.
type keychainNativo struct{}

func (keychainNativo) Ler(servico, conta string) (string, error) {
	cs, cc := C.CString(servico), C.CString(conta)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(cc))
	var dado unsafe.Pointer
	var tamanho C.CFIndex
	if st := C.nfLer(cs, cc, &dado, &tamanho); st != errSecSucesso {
		return "", erroKeychain(st)
	}
	defer C.nfLiberar(dado, tamanho)
	return string(C.GoBytes(dado, C.int(tamanho))), nil
}

func (keychainNativo) Gravar(servico, conta, valor string) error {
	cs, cc := C.CString(servico), C.CString(conta)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(cc))
	b := []byte(valor)
	cv := C.CBytes(b)
	defer C.nfLiberar(cv, C.CFIndex(len(b)))
	clear(b)
	if st := C.nfGravar(cs, cc, cv, C.CFIndex(len(valor))); st != errSecSucesso {
		return erroKeychain(st)
	}
	return nil
}

func (keychainNativo) Apagar(servico, conta string) error {
	cs, cc := C.CString(servico), C.CString(conta)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(cc))
	if st := C.nfApagar(cs, cc); st != errSecSucesso {
		return erroKeychain(st)
	}
	return nil
}

func erroKeychain(st C.OSStatus) error {
	switch int(st) {
	case errSecItemNaoEncontrado:
		return ErrNaoEncontrado
	case errSecFaltaEntitlement:
		return errors.New("o app não tem permissão para usar as Chaves (errSecMissingEntitlement): a edição da loja precisa ser assinada com o perfil de provisionamento (application-identifier); ver docs/lojas.md")
	case errSecInteracaoProibida:
		return errors.New("as Chaves do Mac ainda estão trancadas: entre no Mac e tente de novo")
	}
	texto := "erro desconhecido"
	if m := C.nfMensagem(st); m != nil {
		texto = C.GoString(m)
		C.free(unsafe.Pointer(m))
	}
	return fmt.Errorf("erro nas Chaves do macOS: %s (OSStatus %d)", texto, int(st))
}
