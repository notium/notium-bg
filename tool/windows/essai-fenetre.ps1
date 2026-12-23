# Ouvre la fenêtre de suivi sur une machine Windows de GitHub et en garde une
# image, dist\windows\fenetre.png. Ces machines n'ont pas de carte graphique :
# OpenGL vient de Mesa, dessiné par le processeur, pour cet essai seulement.
# Windows est mis en thème clair : la fenêtre et sa barre de titre doivent
# rester sombres (bug signalé le 23/12/2026).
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

$theme = 'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Themes\Personalize'
New-Item -Force $theme | Out-Null
Set-ItemProperty $theme AppsUseLightTheme 1 -Type DWord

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
Add-Type -Namespace Essai -Name Fenetre -MemberDefinition @'
[StructLayout(LayoutKind.Sequential)] public struct Cadre { public int Gauche, Haut, Droite, Bas; }
[DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr fenetre, out Cadre cadre);
'@
$cadre = [Essai.Fenetre+Cadre]::new()
if (-not [Essai.Fenetre]::GetWindowRect($p.MainWindowHandle, [ref]$cadre)) { throw 'cadre de la fenêtre introuvable' }
$visible = [System.Windows.Forms.Screen]::PrimaryScreen.WorkingArea
Write-Host "fenêtre : $($cadre.Gauche),$($cadre.Haut) à $($cadre.Droite),$($cadre.Bas) ; écran sans la barre des tâches : $visible"
$milieu = [int](($cadre.Gauche + $cadre.Droite) / 2)
# Le bas de la fenêtre peut passer sous la barre des tâches, claire elle aussi.
$bas = [Math]::Min($cadre.Bas, $visible.Bottom) - 40
$clairs = @()
foreach ($point in @(
    @('barre de titre', $milieu, ($cadre.Haut + 12)),
    @('contenu, en haut à gauche', ($cadre.Gauche + 30), ($cadre.Haut + 150)),
    @('contenu, en bas à gauche', ($cadre.Gauche + 30), $bas),
    @('contenu, en bas à droite', ($cadre.Droite - 30), $bas))) {
  $couleur = $image.GetPixel($point[1], $point[2])
  Write-Host "$($point[0]) : $couleur"
  if ([Math]::Max($couleur.R, [Math]::Max($couleur.G, $couleur.B)) -gt 96) { $clairs += $point[0] }
}
$titre = $p.MainWindowTitle
Stop-Process $p
if ($titre -notlike 'Notium BG*version*') { throw "titre inattendu : $titre" }
if ($clairs.Count) { throw "fond clair avec le thème clair de Windows : $($clairs -join ', ')" }
