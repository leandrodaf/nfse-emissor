//go:build darwin

package biometria

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework LocalAuthentication -framework Foundation
#import <LocalAuthentication/LocalAuthentication.h>
#import <Foundation/Foundation.h>
#include <stdlib.h>

static int biometria_disponivel(void) {
	@autoreleasepool {
		LAContext *ctx = [[LAContext alloc] init];
		NSError *erro = nil;
		return [ctx canEvaluatePolicy:LAPolicyDeviceOwnerAuthenticationWithBiometrics error:&erro] ? 1 : 0;
	}
}

// Pede a digital (com a senha do Mac como alternativa do próprio sistema).
// Bloqueia até a resposta: 1 = confirmou, 0 = cancelou/falhou.
static int biometria_autenticar(const char *motivo) {
	@autoreleasepool {
		LAContext *ctx = [[LAContext alloc] init];
		ctx.localizedFallbackTitle = @"";
		__block int ok = 0;
		dispatch_semaphore_t pronto = dispatch_semaphore_create(0);
		NSString *texto = [NSString stringWithUTF8String:motivo];
		[ctx evaluatePolicy:LAPolicyDeviceOwnerAuthenticationWithBiometrics
			localizedReason:texto
			reply:^(BOOL sucesso, NSError *erro) {
				ok = sucesso ? 1 : 0;
				dispatch_semaphore_signal(pronto);
			}];
		dispatch_semaphore_wait(pronto, DISPATCH_TIME_FOREVER);
		return ok;
	}
}
*/
import "C"

import "unsafe"

// Disponivel diz se o Mac tem Touch ID configurado.
func Disponivel() bool { return C.biometria_disponivel() == 1 }

// Autenticar mostra a janela do Touch ID com o motivo e espera a resposta.
func Autenticar(motivo string) error {
	if !Disponivel() {
		return ErrIndisponivel
	}
	cs := C.CString(motivo)
	defer C.free(unsafe.Pointer(cs))
	if C.biometria_autenticar(cs) != 1 {
		return ErrCancelado
	}
	return nil
}
