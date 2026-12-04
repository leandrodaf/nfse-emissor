# Segurança

O Notefy guarda certificados digitais, senhas e dados fiscais de clientes. Se você
achou uma falha de segurança, obrigado por avisar — e por avisar do jeito certo.

## Como avisar

**Não abra issue pública.** Use o aviso privado do GitHub:

1. vá em [Security → Report a vulnerability](https://github.com/leandrodaf/nfse-emissor/security/advisories/new);
2. conte o que achou, em qual versão e sistema, e como reproduzir;
3. se tiver, mande uma sugestão de correção.

Só você e o mantenedor veem o relato. A resposta vem em poucos dias úteis; quando a
correção sair, o aviso é publicado com o crédito para você (se quiser).

## Nunca envie

Nem no aviso privado, nem em issue, PR ou discussão:

- certificado digital (`.pfx`/`.p12`) ou a senha dele;
- senha mestra, senha de backup, senha de e-mail ou chave do assistente;
- banco do app, backup, XML ou PDF de notas reais;
- CPF, CNPJ, nome ou qualquer dado de cliente de verdade.

Para mostrar o problema, use o perfil de desenvolvimento com o governo simulado e o
certificado de teste (veja o [CONTRIBUTING.md](CONTRIBUTING.md)).

## Versões atendidas

Só a versão mais recente recebe correção de segurança. O app avisa quando sai versão
nova; baixe pela página de [releases](https://github.com/leandrodaf/nfse-emissor/releases)
(ou atualize pela loja, se instalou por ela).

## Conferir um download

Cada release traz o `SHA256SUMS.txt` e um atestado de procedência (os pacotes foram
gerados pelo CI deste repositório, a partir da tag). Para conferir:

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing
gh attestation verify Notefy-macos.dmg -R leandrodaf/nfse-emissor
```
