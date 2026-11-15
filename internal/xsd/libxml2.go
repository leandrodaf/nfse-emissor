package xsd

/*
// Linux: libxml2 do sistema (pacote libxml2-dev no build; libxml2 já vem em toda distro).
#cgo linux pkg-config: libxml-2.0

// macOS: liga na libxml2 do próprio sistema (/usr/lib/libxml2.2.dylib, sempre
// presente) com os headers do SDK da Apple (Xcode ou Command Line Tools).
// Nada de Homebrew: o .app roda em qualquer Mac.
#cgo darwin CFLAGS: -I/Library/Developer/CommandLineTools/SDKs/MacOSX.sdk/usr/include/libxml2
#cgo darwin CFLAGS: -I/Applications/Xcode.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk/usr/include/libxml2
#cgo darwin LDFLAGS: -lxml2

// Windows: libxml2 do MSYS2 (MINGW64) ligada estaticamente, para o app
// continuar sendo um .exe único. O pkg-config (--static) dá os headers e as
// dependências; o -Wl,-Bstatic, que o Go põe antes delas, faz o gcc preferir
// as bibliotecas .a. DLLs do próprio Windows (bcrypt) seguem dinâmicas.
#cgo windows CFLAGS: -DLIBXML_STATIC
#cgo windows LDFLAGS: -Wl,-Bstatic
#cgo windows pkg-config: --static libxml-2.0
#include <stdlib.h>
#include <libxml/parser.h>
#include <libxml/xmlschemas.h>
#include <libxml/xmlerror.h>

extern void coletarErroXSD(void *ctx, xmlErrorPtr erro);

static void encaminharErro(void *ctx, xmlErrorPtr erro) {
	coletarErroXSD(ctx, erro);
}

static void silenciar(void *ctx, const char *msg, ...) {}

static xmlSchemaPtr compilarEsquema(const char *caminho, void *ctx) {
	xmlSchemaParserCtxtPtr p = xmlSchemaNewParserCtxt(caminho);
	if (p == NULL) {
		return NULL;
	}
	xmlSchemaSetParserStructuredErrors(p, (xmlStructuredErrorFunc)encaminharErro, ctx);
	xmlSchemaPtr s = xmlSchemaParse(p);
	xmlSchemaFreeParserCtxt(p);
	return s;
}

static int validarDocumento(xmlSchemaPtr s, const char *buf, int tam, void *ctx) {
	// XML_PARSE_NONET: nunca buscar nada na rede durante a validação.
	xmlDocPtr doc = xmlReadMemory(buf, tam, "dps.xml", "UTF-8", XML_PARSE_NONET);
	if (doc == NULL) {
		return -2;
	}
	xmlSchemaValidCtxtPtr v = xmlSchemaNewValidCtxt(s);
	if (v == NULL) {
		xmlFreeDoc(doc);
		return -3;
	}
	xmlSchemaSetValidStructuredErrors(v, (xmlStructuredErrorFunc)encaminharErro, ctx);
	int r = xmlSchemaValidateDoc(v, doc);
	xmlSchemaFreeValidCtxt(v);
	xmlFreeDoc(doc);
	return r;
}

static void prepararLibxml2(void) {
	xmlInitParser();
	// Erros genéricos (fora de um contexto) não devem ir para o stderr.
	xmlSetGenericErrorFunc(NULL, (xmlGenericErrorFunc)silenciar);
}
*/
import "C"

import (
	"fmt"
	"runtime/cgo"
	"strings"
	"sync"
	"unsafe"
)

var prepararUma sync.Once

func prepararLib() {
	prepararUma.Do(func() { C.prepararLibxml2() })
}

// coletor junta as mensagens de erro de uma chamada.
type coletor struct {
	mu        sync.Mutex
	mensagens []string
}

//export coletarErroXSD
func coletarErroXSD(ctx unsafe.Pointer, erro C.xmlErrorPtr) {
	if ctx == nil || erro == nil {
		return
	}
	h := *(*cgo.Handle)(ctx)
	c, ok := h.Value().(*coletor)
	if !ok {
		return
	}
	msg := strings.TrimSpace(C.GoString(erro.message))
	if erro.line > 0 {
		msg = fmt.Sprintf("linha %d: %s", int(erro.line), msg)
	}
	c.mu.Lock()
	c.mensagens = append(c.mensagens, msg)
	c.mu.Unlock()
}

// esquemaC é um xmlSchemaPtr compilado. Depois de compilado ele é só leitura,
// e a libxml2 permite validar vários documentos ao mesmo tempo com ele, cada
// um com o seu próprio contexto de validação.
type esquemaC struct {
	ptr C.xmlSchemaPtr
}

func compilar(caminho string) (*esquemaC, error) {
	prepararLib()
	col := &coletor{}
	h := cgo.NewHandle(col)
	defer h.Delete()

	cCaminho := C.CString(caminho)
	defer C.free(unsafe.Pointer(cCaminho))
	ptr := C.compilarEsquema(cCaminho, unsafe.Pointer(&h))
	if ptr == nil {
		return nil, fmt.Errorf("compilar esquema %s: %s", caminho, strings.Join(col.mensagens, "; "))
	}
	return &esquemaC{ptr: ptr}, nil
}

func (e *esquemaC) validar(xml []byte) []string {
	if len(xml) == 0 {
		return []string{"documento vazio"}
	}
	col := &coletor{}
	h := cgo.NewHandle(col)
	defer h.Delete()

	buf := C.CBytes(xml)
	defer C.free(buf)
	r := C.validarDocumento(e.ptr, (*C.char)(buf), C.int(len(xml)), unsafe.Pointer(&h))
	switch {
	case r == 0:
		return nil
	case r == -2:
		return append([]string{"XML mal formado"}, col.mensagens...)
	case r < 0:
		return []string{"falha interna da libxml2 ao validar"}
	case len(col.mensagens) == 0:
		return []string{"documento não confere com o esquema"}
	default:
		return col.mensagens
	}
}
