<#
.SYNOPSIS
  Empacota a edição da loja do Notefy em MSIX para a Microsoft Store (passo a passo em docs/lojas.md).

.DESCRIPTION
  1. Compila o Notefy com -tags loja (wails build; precisa do MSYS2 no PATH, como no README).
  2. Monta a pasta do pacote: nfse-emissor.exe, ícones gerados de build\appicon.png e o
     AppxManifest.xml de build\windows\msix com a identidade do Partner Center.
  3. Gera build\loja\msix\Notefy.msix com o makeappx do Windows SDK.

  NÃO assina: para enviar à Microsoft Store, o Partner Center assina o MSIX. Para instalar
  e testar antes neste computador, assine com um certificado de teste cujo assunto seja
  igual ao -Publisher (ver docs/lojas.md).

.PARAMETER NomePacote
  Package/Identity/Name do Partner Center (Produto > Identidade do produto).

.PARAMETER Publisher
  Package/Identity/Publisher do Partner Center (CN=...).

.PARAMETER NomePublicador
  Package/Properties/PublisherDisplayName do Partner Center.

.PARAMETER PularBuild
  Usa o build\bin\nfse-emissor.exe que já existe (compilado com -tags loja).

.EXAMPLE
  .\scripts\empacotar-msix.ps1 -NomePacote 12345LeandroFerreira.Notefy -Publisher "CN=XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX" -NomePublicador "Leandro Ferreira"
#>
[CmdletBinding()]
param(
  [string]$NomePacote = $env:MSIX_NOME_PACOTE,
  [string]$Publisher = $env:MSIX_PUBLISHER,
  [string]$NomePublicador = $env:MSIX_NOME_PUBLICADOR,
  [switch]$PularBuild
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$raiz = Split-Path -Parent $PSScriptRoot
Set-Location $raiz

# Marcadores enquanto o Partner Center não deu a identidade: o pacote sai, mas
# só serve para conferir o empacotamento (a Store recusa esses valores).
$rascunho = $false
if (-not $NomePacote) { $NomePacote = 'Notefy.Rascunho'; $rascunho = $true }
if (-not $Publisher) { $Publisher = 'CN=Notefy Rascunho'; $rascunho = $true }
if (-not $NomePublicador) { $NomePublicador = 'Leandro Ferreira' }

$wails = Get-Content (Join-Path $raiz 'wails.json') -Raw | ConvertFrom-Json
$versao = $wails.info.productVersion
if ($versao -notmatch '^\d+\.\d+\.\d+$') { throw "productVersion inválida no wails.json: $versao" }
$versaoPacote = "$versao.0"

# makeappx (e makepri, se houver) do Windows SDK mais novo instalado.
function Achar-FerramentaSDK([string]$nome) {
  $kits = Join-Path ${env:ProgramFiles(x86)} 'Windows Kits\10\bin'
  if (-not (Test-Path $kits)) { return $null }
  $achados = Get-ChildItem -Path $kits -Recurse -Filter $nome -ErrorAction SilentlyContinue |
    Where-Object { $_.FullName -match '\\x64\\' } |
    Sort-Object FullName
  if ($achados) { return ($achados | Select-Object -Last 1).FullName }
  return $null
}
$makeappx = Achar-FerramentaSDK 'makeappx.exe'
if (-not $makeappx) { throw 'makeappx.exe não encontrado: instale o Windows SDK (Visual Studio Installer ou https://developer.microsoft.com/windows/downloads/windows-sdk/).' }
$makepri = Achar-FerramentaSDK 'makepri.exe'

if (-not $PularBuild) {
  Write-Host "==> Compilando o Notefy $versao (edição da loja)"
  $ldflags = "-X main.googleClientID=$($env:GOOGLE_CLIENT_ID) -X main.googleClientSecret=$($env:GOOGLE_CLIENT_SECRET)"
  & wails build -clean -trimpath -tags loja -ldflags $ldflags
  if ($LASTEXITCODE -ne 0) { throw "wails build falhou ($LASTEXITCODE)" }
}
$exe = Join-Path $raiz 'build\bin\nfse-emissor.exe'
if (-not (Test-Path $exe)) { throw "Não achei $exe" }

$saida = Join-Path $raiz 'build\loja\msix'
$pasta = Join-Path $saida 'pacote'
if (Test-Path $saida) { Remove-Item -Recurse -Force $saida }
New-Item -ItemType Directory -Force -Path (Join-Path $pasta 'Assets') | Out-Null
Copy-Item $exe $pasta

Write-Host '==> Ícones'
Add-Type -AssemblyName System.Drawing
$origem = [System.Drawing.Image]::FromFile((Join-Path $raiz 'build\appicon.png'))
try {
  foreach ($icone in @(@{ Nome = 'StoreLogo.png'; Lado = 50 }, @{ Nome = 'Square44x44Logo.png'; Lado = 44 }, @{ Nome = 'Square150x150Logo.png'; Lado = 150 })) {
    $bmp = New-Object System.Drawing.Bitmap $icone.Lado, $icone.Lado
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
    $g.DrawImage($origem, 0, 0, $icone.Lado, $icone.Lado)
    $g.Dispose()
    $bmp.Save((Join-Path $pasta "Assets\$($icone.Nome)"), [System.Drawing.Imaging.ImageFormat]::Png)
    $bmp.Dispose()
  }
} finally {
  $origem.Dispose()
}

Write-Host '==> AppxManifest.xml'
$manifesto = Get-Content (Join-Path $raiz 'build\windows\msix\AppxManifest.xml') -Raw -Encoding UTF8
$esc = { param($s) [System.Security.SecurityElement]::Escape($s) }
$manifesto = $manifesto.Replace('__NOME_PACOTE__', (& $esc $NomePacote))
$manifesto = $manifesto.Replace('__PUBLISHER__', (& $esc $Publisher))
$manifesto = $manifesto.Replace('__NOME_PUBLICADOR__', (& $esc $NomePublicador))
$manifesto = $manifesto.Replace('__VERSAO__', $versaoPacote)
[System.IO.File]::WriteAllText((Join-Path $pasta 'AppxManifest.xml'), $manifesto, (New-Object System.Text.UTF8Encoding $false))

if ($makepri) {
  Write-Host '==> resources.pri'
  $priconfig = Join-Path $saida 'priconfig.xml'
  & $makepri createconfig /cf $priconfig /dq pt-BR /o | Out-Null
  & $makepri new /pr $pasta /cf $priconfig /of (Join-Path $pasta 'resources.pri') /o | Out-Null
  if ($LASTEXITCODE -ne 0) { throw "makepri falhou ($LASTEXITCODE)" }
}

Write-Host '==> makeappx'
$msix = Join-Path $saida 'Notefy.msix'
& $makeappx pack /d $pasta /p $msix /o
if ($LASTEXITCODE -ne 0) { throw "makeappx falhou ($LASTEXITCODE)" }

Write-Host ''
Write-Host "Pronto (sem assinatura): $msix"
if ($rascunho) {
  Write-Warning 'Identidade de rascunho: passe -NomePacote e -Publisher do Partner Center antes de enviar à Store.'
}
Write-Host 'Para a Store: envie este .msix no Partner Center (ele assina). Para testar aqui: ver docs/lojas.md.'
