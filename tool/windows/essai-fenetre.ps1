# Ouvre la fenêtre de suivi sur une machine Windows de GitHub et en garde une
# image, dist\windows\fenetre.png. Ces machines n'ont pas de carte graphique :
# OpenGL vient de Mesa, dessiné par le processeur, pour cet essai seulement.
$ErrorActionPreference = 'Stop'
if (-not $env:GITHUB_ACTIONS) { throw 'à lancer seulement sur une machine jetable de GitHub Actions' }
C:\msys64\usr\bin\pacman.exe -Sy --noconfirm --needed mingw-w64-ucrt-x86_64-mesa | Select-Object -Last 3
if ($LASTEXITCODE -ne 0) { throw 'Mesa n''a pas pu être installé' }

$dossier = Join-Path $env:RUNNER_TEMP 'fenetre'
New-Item -ItemType Directory -Force $dossier | Out-Null
Copy-Item dist\windows\notium-bg.exe $dossier
Copy-Item C:\msys64\ucrt64\bin\opengl32.dll $dossier
Get-ChildItem C:\msys64\ucrt64\bin\libgallium*.dll | Copy-Item -Destination $dossier
$env:PATH = "C:\msys64\ucrt64\bin;$env:PATH"
$env:GALLIUM_DRIVER = 'llvmpipe'

$p = Start-Process "$dossier\notium-bg.exe" -ArgumentList 'fenetre', '-state', "$dossier\etat", '-config', "$dossier\reglages.json" -PassThru -RedirectStandardError "$dossier\erreurs.txt"
Start-Sleep 15
$p.Refresh()
Get-Content "$dossier\erreurs.txt"
if ($p.HasExited) { throw "la fenêtre s'est fermée : code $($p.ExitCode)" }
Write-Host "titre : $($p.MainWindowTitle)"

Add-Type -AssemblyName System.Drawing, System.Windows.Forms
$ecran = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$image = [System.Drawing.Bitmap]::new($ecran.Width, $ecran.Height)
[System.Drawing.Graphics]::FromImage($image).CopyFromScreen(0, 0, 0, 0, $image.Size)
$image.Save((Join-Path (Get-Location) 'dist\windows\fenetre.png'))
$titre = $p.MainWindowTitle
Stop-Process $p
if ($titre -notlike 'Notium BG*version*') { throw "titre inattendu : $titre" }
