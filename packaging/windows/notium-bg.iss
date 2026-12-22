; Installateur de Notium BG pour Windows 10 (version 1903 ou plus) et 11,
; 64 bits. Fabriqué par .github/workflows/windows.yml avec Inno Setup 6 :
;
;   ISCC /DVersion=0.5.0 packaging\windows\notium-bg.iss
;
; après avoir placé notium-bg.exe dans dist\windows (tool/windows/build.sh).
;
; Pour l'utilisateur courant, sans droits d'administrateur, il installe
; notium-bg.exe, télécharge Git et les modèles de transcription (empreintes
; vérifiées), ajoute « Notium BG » au menu Démarrer et démarre le service, puis
; à chaque ouverture de session. Relancer un installateur plus récent met à
; jour ; les modèles et Git déjà présents ne sont pas téléchargés de nouveau.
;
; Fichier en UTF-8 avec BOM : sans lui, Inno Setup perd les accents.

#ifndef Version
  #error Version manquante : ISCC /DVersion=X.Y.Z
#endif

; Git pour Windows, édition MinGit, telle que publiée par le projet (version
; stable du 30/11/2026). Pour en changer : version stable d'au moins 10 jours.
#define GitVersion "2.56.1.2"
#define GitUrl "https://github.com/git-for-windows/git/releases/download/v2.56.1.windows.2/MinGit-2.56.1.2-64-bit.zip"
#define GitSha256 "e9a9cad9be796c049d2bf709aadb728d85615011675b8e0c67548bda66f30d28"

; Mêmes modèles que install.sh (packaging/windows_test.go le vérifie).
#define ModelesUrl "https://github.com/notium/notium-bg/releases/download/modeles-1"
#define ModeleSha256 "64d182b440b98d5203c4f9bd541544d84c605196c4f7b845dfa11fb23594d1e2"
#define VadSha256 "2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987"

[Setup]
; Ne jamais changer AppId : Windows y reconnaît une mise à jour.
AppId=org.notium.NotiumBG
AppName=Notium BG
AppVersion={#Version}
AppVerName=Notium BG {#Version}
AppPublisher=Notium
AppPublisherURL=https://github.com/notium/notium-bg
AppSupportURL=https://github.com/notium/notium-bg
PrivilegesRequired=lowest
DefaultDirName={autopf}\Notium BG
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableWelcomePage=no
; notium-bg.exe est en 64 bits, avec les instructions AVX2 (InitializeSetup).
ArchitecturesAllowed=x64os
ArchitecturesInstallIn64BitMode=x64os
MinVersion=10.0.18362
; Le service n'a pas de fenêtre à fermer : ArreterNotiumBG s'en charge.
CloseApplications=no
SourceDir=..\..
OutputDir=dist\windows
OutputBaseFilename=notium-bg-{#Version}-windows-setup
SetupIconFile=packaging\windows\notium-bg.ico
UninstallDisplayIcon={app}\notium-bg.exe
WizardStyle=modern
Compression=lzma2
SolidCompression=yes

[Languages]
Name: "fr"; MessagesFile: "compiler:Languages\French.isl"

[Messages]
fr.WelcomeLabel2=Notium BG transcrit en texte, sur ce poste, les notes vocales enregistrées avec Notium.%n%nLa première installation télécharge environ 3 Go : le modèle de transcription et Git. Prévoyez 7 Go libres pendant l'installation, 3,5 Go ensuite.

[Files]
Source: "dist\windows\notium-bg.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "SBOM.csv"; DestDir: "{app}"; Flags: ignoreversion
Source: "licenses\*"; DestDir: "{app}\licenses"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\Notium BG"; Filename: "{app}\notium-bg.exe"; Parameters: "fenetre"; Comment: "Transcription des notes vocales de Notium"

[Registry]
; Le service démarre à l'ouverture de session de l'utilisateur.
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "Notium BG"; ValueData: """{app}\notium-bg.exe"" run"; Flags: uninsdeletevalue

[Run]
; Clé SSH réservée à Notium BG, créée la première fois et réutilisée ensuite ; la fenêtre la montre.
Filename: "{app}\notium-bg.exe"; Parameters: "cle-ssh"; StatusMsg: "Création de la clé SSH de Notium BG…"
Filename: "{app}\notium-bg.exe"; Parameters: "run"; Flags: nowait
Filename: "{app}\notium-bg.exe"; Parameters: "fenetre"; Description: "Ouvrir Notium BG pour associer le dépôt des notes"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
Type: filesandordirs; Name: "{app}\git"
; Créé par PrepareToInstall, avant l'installation : Inno Setup ne le retire pas
; de lui-même.
Type: dirifempty; Name: "{app}"
; Clé SSH de Notium BG (sshkey.DefaultPath) et sa configuration, retirées avec
; lui ; les autres clés restent. Une mise à jour ne passe pas par ici.
Type: files; Name: "{%USERPROFILE}\.ssh\id_ed25519_notium-bg"
Type: files; Name: "{%USERPROFILE}\.ssh\id_ed25519_notium-bg.pub"
Type: filesandordirs; Name: "{localappdata}\notium-bg\ssh"

[Code]
var
  Page: TDownloadWizardPage;

function IsProcessorFeaturePresent(Feature: Cardinal): Boolean;
  external 'IsProcessorFeaturePresent@kernel32.dll stdcall';

function InitializeSetup: Boolean;
begin
  Result := IsProcessorFeaturePresent(40); { PF_AVX2_INSTRUCTIONS_AVAILABLE }
  if not Result then
    SuppressibleMsgBox('Le processeur de ce poste est trop ancien pour Notium BG (instructions AVX2 absentes).',
      mbCriticalError, MB_OK, IDOK);
end;

procedure InitializeWizard;
begin
  Page := CreateDownloadPage('Téléchargement',
    'Installation de Git et des modèles de transcription (environ 3 Go la première fois).', nil);
end;

{ Les modèles restent dans le même dossier que ceux lus par notium-bg.exe
  (modelsDir), hors de l'application : une désinstallation les garde. }
function Modeles(Nom: String): String;
begin
  Result := ExpandConstant('{localappdata}\notium-bg\models\') + Nom;
end;

{ Télécharge Url dans Fichier, sauf s'il existe. Fichier n'apparaît que
  complet : avec Sha256, une fois l'empreinte vérifiée. Un fichier fini n'est
  donc pas repris si l'installation est interrompue plus loin. }
procedure Telecharger(Url, Sha256, Fichier: String);
var
  Nom: String;
begin
  if FileExists(Fichier) then
    exit;
  Nom := ExtractFileName(Fichier);
  Page.Clear;
  Page.Add(Url, Nom, Sha256);
  Page.Download;
  if not ForceDirectories(ExtractFileDir(Fichier)) or
     not RenameFile(ExpandConstant('{tmp}\') + Nom, Fichier) then
    RaiseException('Impossible d''écrire ' + Fichier);
end;

{ Whisper large-v3 est publié en deux parties : GitHub limite un fichier à
  2 Gio. }
procedure TelechargerModele;
var
  Modele, Commande: String;
  Libre, Total: Int64;
  Code: Integer;
begin
  Modele := Modeles('ggml-large-v3.bin');
  if FileExists(Modele) then
    exit;
  if GetSpaceOnDisk64(ExpandConstant('{localappdata}'), Libre, Total) and (Libre < 7000000000)
     and not FileExists(Modele + '.partie-1') then
    RaiseException('Il faut 7 Go libres sur le disque pour installer le modèle de transcription.');
  Telecharger('{#ModelesUrl}/ggml-large-v3.bin.partie-1', '', Modele + '.partie-1');
  Telecharger('{#ModelesUrl}/ggml-large-v3.bin.partie-2', '', Modele + '.partie-2');

  Page.SetText('Assemblage et vérification du modèle de transcription…', '');
  Commande := Format('/D /C "copy /B /Y "%s.partie-1"+"%s.partie-2" "%s.partiel" >NUL"', [Modele, Modele, Modele]);
  if not Exec(ExpandConstant('{cmd}'), Commande, '', SW_HIDE, ewWaitUntilTerminated, Code) or (Code <> 0) then
    RaiseException('Impossible d''assembler le modèle de transcription (disque plein ?).');
  DeleteFile(Modele + '.partie-1');
  DeleteFile(Modele + '.partie-2');
  if CompareText(GetSHA256OfFile(Modele + '.partiel'), '{#ModeleSha256}') <> 0 then begin
    DeleteFile(Modele + '.partiel');
    RaiseException('Le modèle de transcription téléchargé est abîmé. Relancez l''installation.');
  end;
  if not RenameFile(Modele + '.partiel', Modele) then
    RaiseException('Impossible d''écrire ' + Modele);
end;

function GitInstalle: Boolean;
var
  Installee: AnsiString;
begin
  Result := LoadStringFromFile(ExpandConstant('{app}\git\version-notium-bg.txt'), Installee)
    and (Installee = '{#GitVersion}');
end;

function NextButtonClick(CurPageID: Integer): Boolean;
begin
  Result := True;
  if CurPageID <> wpReady then
    exit;
  Page.Show;
  try
    try
      if not GitInstalle then
        Telecharger('{#GitUrl}', '{#GitSha256}', ExpandConstant('{tmp}\git\mingit.zip'));
      Telecharger('{#ModelesUrl}/ggml-silero-v6.2.0.bin', '{#VadSha256}', Modeles('ggml-silero-v6.2.0.bin'));
      TelechargerModele;
    except
      Result := False;
      if Page.AbortedByUser then
        Log('Téléchargement interrompu par l''utilisateur.')
      else begin
        Log('Échec : ' + GetExceptionMessage);
        SuppressibleMsgBox(AddPeriod(GetExceptionMessage), mbCriticalError, MB_OK, IDOK);
      end;
    end;
  finally
    Page.Hide;
  end;
end;

{ Arrête le service et la fenêtre de cette installation, et les commandes git
  qu'ils ont lancées. Une transcription en cours reprend au tronçon suivant. }
procedure ArreterNotiumBG;
var
  Code: Integer;
begin
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /T /IM notium-bg.exe', '', SW_HIDE, ewWaitUntilTerminated, Code);
  Sleep(500); { Windows libère notium-bg.exe un instant après. }
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Git: String;
  Code: Integer;
begin
  Result := '';
  ArreterNotiumBG;
  if GitInstalle then
    exit;
  Git := ExpandConstant('{app}\git');
  DelTree(Git, True, True, True);
  { tar.exe fait partie de Windows depuis 2018 et sait lire un zip. }
  if not ForceDirectories(Git) or
     not Exec(ExpandConstant('{sys}\tar.exe'), Format('-xf "%s" -C "%s"', [ExpandConstant('{tmp}\git\mingit.zip'), Git]),
       '', SW_HIDE, ewWaitUntilTerminated, Code) or (Code <> 0) or
     not FileExists(Git + '\cmd\git.exe') or
     not SaveStringToFile(Git + '\version-notium-bg.txt', '{#GitVersion}', False) then
    Result := 'Git n''a pas pu être installé dans ' + Git + '.';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
    ArreterNotiumBG;
end;
