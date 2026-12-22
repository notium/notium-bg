# Licences tierces

Un fichier `<identifiant SPDX>.txt` par licence citée dans `SBOM.csv` : le
texte standard de la licence, suivi des droits d'auteur des dépendances
concernées. `go run ./tool/sbom -check` échoue si un texte manque.

La licence de Notium BG elle-même (CeCILL v2.1) est dans `LICENSE`, à la
racine, hors SBOM.

## Git pour Windows

L'installateur Windows contient des programmes de Git pour Windows 2.56.1.2,
non modifiés, dont certains sous licence GPL ou LGPL. Leur code source est
publié par leurs auteurs :

- Git : <https://github.com/git-for-windows/git/tree/v2.56.1.windows.2> ;
- recettes et correctifs des autres programmes :
  <https://github.com/git-for-windows/MINGW-packages>,
  <https://github.com/git-for-windows/MSYS2-packages> et
  <https://github.com/git-for-windows/build-extra> ;
- archives des sources de MSYS2 : <https://repo.msys2.org/>, dossiers
  `sources`.

Les versions exactes sont dans `git\etc\package-versions.txt`, à côté de
`notium-bg.exe`.
