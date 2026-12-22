# Lance sous Windows les tests construits par tool/windows/build.sh --tests,
# chacun dans le dossier de ses sources (fichiers d'essai de testdata).
#
#   powershell -File tool\windows\tests.ps1
$racine = (Resolve-Path "$PSScriptRoot\..\..").Path
$tests = Join-Path $racine 'dist\windows\tests'
$env:NOTIUM_WHISPER_TEST_MODEL = Join-Path $racine 'dist\windows\essai\ggml-tiny.bin'
$echecs = @()
$essais = @(Get-ChildItem $tests -Recurse -Filter essai.exe)
if ($essais.Count -eq 0) { throw "aucun test dans $tests" }
foreach ($essai in $essais) {
  $paquet = $essai.DirectoryName.Substring($tests.Length + 1)
  Push-Location (Join-Path $racine $paquet)
  & $essai.FullName '-test.timeout=5m'
  if ($LASTEXITCODE -ne 0) { $echecs += $paquet; Write-Host "ÉCHEC $paquet" } else { Write-Host "ok $paquet" }
  Pop-Location
}
if ($echecs.Count) { Write-Host "Paquets en échec : $($echecs -join ', ')"; exit 1 }
exit 0
