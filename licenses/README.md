# Licences tierces

Un fichier `<identifiant SPDX>.txt` par licence citée dans `SBOM.csv` : le
texte standard de la licence, suivi des droits d'auteur des dépendances
concernées. `go run ./tool/sbom -check` échoue si un texte manque.

La licence de Notium BG elle-même (CeCILL v2.1) est dans `LICENSE`, à la
racine, hors SBOM.
