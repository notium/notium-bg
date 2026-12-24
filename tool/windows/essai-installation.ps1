# Essaie l'installateur sur une machine Windows jetable (GitHub Actions) :
# installation, transcription d'un enregistrement dans un dépôt temporaire,
# mise à jour, puis désinstallation. Ne pas lancer sur un vrai poste : le
# script touche au Notium BG installé et aux clés SSH connues.
#
#   essai-installation.ps1 -Installateur X-setup.exe -Version X -Voix voix.ogg -PetitModele ggml-tiny.bin
param(
  [Parameter(Mandatory)] [string] $Installateur,
  [Parameter(Mandatory)] [string] $Version,
  [Parameter(Mandatory)] [string] $Voix,
  [Parameter(Mandatory)] [string] $PetitModele
)
$ErrorActionPreference = 'Stop'
if (-not $env:GITHUB_ACTIONS) { throw 'à lancer seulement sur une machine jetable de GitHub Actions' }

$app = "$env:LOCALAPPDATA\Programs\Notium BG"
$exe = "$app\notium-bg.exe"
$donnees = "$env:LOCALAPPDATA\notium-bg"
$cleRun = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$travail = Join-Path $env:RUNNER_TEMP 'essai notium é' # espace et accent voulus
New-Item -ItemType Directory -Force $travail | Out-Null

function Verifier([bool] $vrai, [string] $quoi) {
  if (-not $vrai) { throw "ÉCHEC : $quoi" }
  Write-Host "ok : $quoi"
}

# Lance une commande, attend sa fin et rend sa sortie. notium-bg.exe est une
# application à fenêtre : PowerShell ne l'attendrait pas de lui-même.
function Lancer([string] $fichier, [string[]] $arguments) {
  $sortie = Join-Path $travail 'sortie.txt'; $erreurs = Join-Path $travail 'erreurs.txt'
  $p = Start-Process $fichier -ArgumentList $arguments -PassThru -Wait -RedirectStandardOutput $sortie -RedirectStandardError $erreurs
  [pscustomobject]@{ Code = $p.ExitCode; Texte = [string](Get-Content $sortie, $erreurs -Raw -Encoding utf8) }
}

function Installer {
  $journal = Join-Path $travail 'installation.log'
  $p = Start-Process $Installateur -ArgumentList '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', "/LOG=`"$journal`"" -PassThru
  if (-not $p.WaitForExit(20 * 60 * 1000)) { Get-Content $journal -Tail 40; throw 'installation trop longue' }
  if ($p.ExitCode -ne 0) { Get-Content $journal -Tail 40; throw "installation : code $($p.ExitCode)" }
}

function ServiceActif {
  foreach ($i in 1..20) {
    $p = @(Get-CimInstance Win32_Process -Filter "Name='notium-bg.exe'" | Where-Object CommandLine -match ' run$')
    if ($p.Count -eq 1) { return $p[0] }
    Start-Sleep -Milliseconds 500
  }
  $null
}

# Réglages qui associent le dépôt $depot, comme la fenêtre ; rend leur chemin.
function Reglages($depot) {
  $fichier = Join-Path $travail "reglages-$(New-Guid).json"
  [IO.File]::WriteAllText($fichier, (@{ repos = @($depot) } | ConvertTo-Json))
  "`"$fichier`""
}

Write-Host '== Première installation'
$debut = Get-Date
Installer
Write-Host ("installée en {0:n0} s" -f ((Get-Date) - $debut).TotalSeconds)
$r = Lancer $exe '-version'
Verifier ($r.Texte.Trim() -eq "notium-bg $Version") "notium-bg -version : $($r.Texte.Trim())"
Verifier ((Get-FileHash "$donnees\models\ggml-large-v3.bin").Hash -eq '64d182b440b98d5203c4f9bd541544d84c605196c4f7b845dfa11fb23594d1e2') 'Whisper large-v3 entier'
Verifier (@(Get-ChildItem "$donnees\models").Count -eq 2) 'aucun reste de téléchargement'
Verifier ((Get-ItemProperty $cleRun).'Notium BG' -eq "`"$exe`" run") 'démarrage à l''ouverture de session'
Verifier (Test-Path "$env:APPDATA\Microsoft\Windows\Start Menu\Programs\Notium BG.lnk") 'entrée du menu Démarrer'
Verifier ((Get-Content "$env:USERPROFILE\.ssh\notium_bg.pub") -match '^ssh-ed25519 .* notium_bg$') 'clé SSH créée'
$cle = (Get-FileHash "$env:USERPROFILE\.ssh\notium_bg").Hash
$service = ServiceActif
Verifier ($null -ne $service) 'service démarré'
Start-Sleep 3
Verifier ((Get-Process -Id $service.ProcessId).PriorityClass -eq 'BelowNormal') 'service en priorité basse'
Verifier (@(Get-ChildItem "$donnees\journal\*.jsonl").Count -ge 1) 'journal du service écrit'
$r = Lancer $exe 'run', '-once'
Verifier ($r.Texte -match 'utilise déjà ce dossier') 'un seul service à la fois'

$r = Lancer "$app\git\cmd\git.exe" '--version'
Verifier ($r.Texte -match '^git version \d') "Git embarqué : $($r.Texte.Trim())"
Verifier (-not (Select-String -Quiet 'github.com/git-for-windows' (Join-Path $travail 'installation.log'))) 'Git non téléchargé'

Write-Host '== Transcription, avec le Git installé seulement'
$gitTest = (Get-Command git).Source
$distant = Join-Path $travail 'distant.git'; $telephone = Join-Path $travail 'telephone'
$env:GIT_COMMITTER_DATE = $env:GIT_AUTHOR_DATE = '2026-12-01T09:00:00Z' # note calme
& $gitTest init -q --bare --initial-branch=main $distant
& $gitTest clone -q $distant $telephone 2>$null
$vocal = '.notium_voice/2026/12/01/20261201_090000_000001'
New-Item -ItemType Directory -Force "$telephone\.notium_voice\2026\12\01", "$telephone\Idées" | Out-Null
Copy-Item $Voix "$telephone\$vocal.ogg"
$note = "Première ligne`n{{Voice}}({{notium_voice}}/2026/12/01/20261201_090000_000001.ogg)`nDernière ligne`n"
[IO.File]::WriteAllText("$telephone\Idées\20261201_090000_000001.md", $note)
& $gitTest -C $telephone -c core.autocrlf=false add .
& $gitTest -C $telephone -c user.name=Essai -c user.email=essai@example.org commit -q -m essai
& $gitTest -C $telephone push -q origin HEAD:refs/heads/main
Remove-Item Env:GIT_COMMITTER_DATE, Env:GIT_AUTHOR_DATE

$chemin = $env:PATH
$env:PATH = "$env:SystemRoot\System32;$env:SystemRoot" # comme un poste sans Git
Verifier ($null -eq (Get-Command git -ErrorAction SilentlyContinue)) 'pas d''autre Git'
$etat = Join-Path $travail 'état'
# Petit modèle sans vrais poids, dans un dossier accentué : ouverture seulement.
Copy-Item $PetitModele (Join-Path $travail 'modèle.bin')
$r = Lancer $exe 'run', '-once', '-config', (Reglages $distant), '-state', "`"$travail\petit`"", '-model', "`"$travail\modèle.bin`"", '-vad-model', '""'
Verifier ($r.Code -eq 0) "modèle dans un dossier accentué $($r.Texte)"
$env:PATH = $chemin
& $gitTest -C $distant update-ref refs/heads/main (& $gitTest -C $telephone rev-parse HEAD) # efface cet essai
$env:PATH = "$env:SystemRoot\System32;$env:SystemRoot"

$debut = Get-Date
$r = Lancer $exe 'run', '-once', '-config', (Reglages $distant), '-state', "`"$etat`""
$duree = ((Get-Date) - $debut).TotalSeconds
Write-Host ("transcrit en {0:n0} s" -f $duree)
Verifier ($r.Code -eq 0) "passage réussi $($r.Texte)"
# Sans les instructions AVX2 (tool/deps/build.sh), il fallait 817 s.
Verifier ($duree -lt 400) 'instructions rapides du processeur utilisées'
$r = Lancer $exe 'taches', '-state', "`"$etat`""
Write-Host $r.Texte

Write-Host '== ssh fourni avec Git'
$ssh = "$env:USERPROFILE\.ssh"
if (Test-Path "$ssh\known_hosts") { Rename-Item "$ssh\known_hosts" known_hosts.avant }
$r = Lancer $exe 'run', '-once', '-config', (Reglages 'git@github.com:notium/absent.git'), '-state', "`"$travail\ssh`""
Verifier ($r.Texte -match 'hôte SSH non reconnu') 'serveur inconnu signalé sans la clé de Notium BG'
# Avec sa clé, Notium BG connaît GitHub, même sans ~/.ssh/known_hosts.
$r = Lancer $exe 'cle-ssh', '-state', "`"$travail\ssh`""
Verifier ($r.Texte.Trim() -eq (Get-Content "$ssh\notium_bg.pub").Trim()) 'clé existante réutilisée'
$officielles = (Invoke-RestMethod https://api.github.com/meta).ssh_keys | ForEach-Object { "github.com $_" } | Sort-Object
$connues = Get-Content "$travail\ssh\ssh\known_hosts" | Where-Object { $_ } | Sort-Object
Verifier (($officielles -join "`n") -ceq ($connues -join "`n")) 'clés de serveur de GitHub à jour'
$r = Lancer $exe 'run', '-once', '-config', (Reglages 'git@github.com:notium/absent.git'), '-state', "`"$travail\ssh`""
Verifier ($r.Texte -match 'clé SSH refusée') 'GitHub reconnu ; il refuse la clé, inconnue de lui'
# Vraie connexion avec cette clé, au serveur ssh de cette machine.
$autorisees = "$env:ProgramData\ssh\administrators_authorized_keys"
Start-Service sshd
Copy-Item "$ssh\notium_bg.pub" $autorisees
icacls $autorisees /inheritance:r /grant 'SYSTEM:F' /grant 'BUILTIN\Administrators:F' | Out-Null
$r = Lancer "$app\git\usr\bin\ssh.exe" '-F', "`"$travail\ssh\ssh\config`"", '-o', 'BatchMode=yes', '-o', 'StrictHostKeyChecking=accept-new', "$env:USERNAME@localhost", 'echo', 'connecte'
Verifier ($r.Texte -match 'connecte') "clé acceptée par un serveur ssh $($r.Texte)"

Write-Host '== Clé propre à un espace, avec le Git installé seulement'
# git passe ses commandes au serveur entre apostrophes, que cmd.exe ne lit pas.
$bash = "$env:ProgramFiles\Git\bin\bash.exe"
New-ItemProperty 'HKLM:\SOFTWARE\OpenSSH' -Name DefaultShell -Value $bash -PropertyType String -Force | Out-Null
Restart-Service sshd
$espace = "$env:RUNNER_TEMP\espace.git"
& $gitTest config --global --add safe.directory '*'
& $gitTest clone -q --bare $distant $espace 2>$null
$env:NOTIUM_ESSAI_SSH_URL = "$env:USERNAME@localhost:$($espace.Replace('\', '/'))"
$env:NOTIUM_ESSAI_SSH_CLES = $autorisees
# Avec la clé commune, un serveur doit déjà être connu.
$empreinte = Get-Content "$env:ProgramData\ssh\ssh_host_ed25519_key.pub"
[IO.File]::AppendAllText("$ssh\known_hosts", "localhost $empreinte`n")
$env:PATH = "$app\git\cmd;$env:SystemRoot\System32;$env:SystemRoot"
$essai = (Resolve-Path "$PSScriptRoot\..\..\dist\windows\tests\internal\gitrepo\essai.exe").Path
$r = Lancer $essai '-test.v', '-test.timeout=3m', '-test.run=^TestCABG14WindowsUsesOnlyTheKeyOfTheSpace$'
Write-Host $r.Texte
Verifier ($r.Code -eq 0 -and $r.Texte -match '--- PASS: TestCABG14Windows') 'seule la clé de l''espace sert'
Remove-Item Env:NOTIUM_ESSAI_SSH_URL, Env:NOTIUM_ESSAI_SSH_CLES
$env:PATH = $chemin

& $gitTest -C $telephone -c core.autocrlf=false pull -q origin main
$lue = [IO.File]::ReadAllText("$telephone\Idées\20261201_090000_000001.md")
Write-Host $lue
$lignes = $lue.Split("`n")
Verifier (-not $lue.Contains("`r")) 'fins de ligne gardées'
Verifier ($lignes[0] -eq 'Première ligne' -and $lignes[1].StartsWith('{{Voice}}') -and $lue.EndsWith("Dernière ligne`n")) 'lignes de la note gardées'
Verifier ($lignes[2] -match '^> .*country') 'citation sous la ligne {{Voice}}'
Verifier (Test-Path "$telephone\$vocal.transcript.json") 'fichier de transcription envoyé'

Write-Host '== Mise à jour pendant que le service tourne'
'{"calm_minutes": 5}' | Set-Content -Encoding ascii "$donnees\reglages.json"
$avant = (ServiceActif).ProcessId
'ancien' | Set-Content "$app\git\ancien.txt" # reste d'un Git précédent
$debut = Get-Date
Installer
Verifier (((Get-Date) - $debut).TotalSeconds -lt 120) 'rien de téléchargé de nouveau'
$apres = ServiceActif
Verifier ($null -ne $apres -and $apres.ProcessId -ne $avant) 'service redémarré'
Verifier (-not (Test-Path "$app\git\ancien.txt") -and (Test-Path "$app\git\cmd\git.exe")) 'Git remplacé en entier'
Verifier ((Get-Content "$donnees\reglages.json" -Raw) -match '"calm_minutes": 5') 'réglages gardés'
Verifier ((Get-FileHash "$env:USERPROFILE\.ssh\notium_bg").Hash -eq $cle) 'clé SSH gardée'

Write-Host '== Désinstallation'
# Comme après l'association d'un dépôt : git y met des fichiers en lecture seule.
& $gitTest clone -q $distant "$donnees\depot" 2>$null
Verifier (Test-Path "$donnees\depot\.git\objects") 'clone des notes en place'
'autre clé' | Set-Content "$env:USERPROFILE\.ssh\id_essai"
Start-Process "$app\unins000.exe" -ArgumentList '/VERYSILENT', '/SUPPRESSMSGBOXES', "/LOG=`"$travail\retrait.log`"" -Wait
foreach ($i in 1..20) { if (Test-Path $app) { Start-Sleep 1 } }
if (Test-Path $app) {
  Get-ChildItem $app -Recurse | Select-Object -First 30 -ExpandProperty FullName
  Get-Content "$travail\retrait.log" -Tail 60
}
Verifier (-not (Test-Path $app)) 'application retirée'
Verifier (@(Get-Process notium-bg -ErrorAction SilentlyContinue).Count -eq 0) 'service arrêté'
Verifier ($null -eq (Get-ItemProperty $cleRun).'Notium BG') 'démarrage automatique retiré'
if (Test-Path $donnees) { Get-ChildItem $donnees -Recurse -Force | Select-Object -First 30 -ExpandProperty FullName }
Verifier (-not (Test-Path $donnees)) 'réglages, copie des notes, journal et modèles supprimés'
Verifier (Test-Path $distant) 'dépôt distant intact'
Verifier (@(Get-ChildItem "$env:USERPROFILE\.ssh" -Filter '*notium_bg*').Count -eq 0) 'clé SSH de Notium BG supprimée'
Verifier (Test-Path "$env:USERPROFILE\.ssh\id_essai") 'autres clés gardées'
