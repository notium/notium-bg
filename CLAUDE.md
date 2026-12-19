# Consignes pour les développements de Notium BG

- **Chaque bug signalé reçoit un test de non-régression** qui échoue avant la correction et passe après. Le nom du test mentionne le bug et sa date de signalement. Règle demandée par Bertrand le 17/12/2026, valable pour tous les développements futurs.
- Chaque critère d'acceptation de la conception (`CA-BG-…`) est couvert par un test qui le cite.
- **Dépendances** (demande de Bertrand du 18/12/2026) : le code source de toute dépendance Go est copié dans `vendor/` (`go mod vendor`) ; chaque dépendance directe est forkée sous l'organisation `notium`, figée sur un commit et référencée par une directive `replace` dans `go.mod`. Toute nouvelle dépendance passe ensuite par `go run ./tool/sbom` (le test `tool/sbom` le vérifie).
- **Forks : prévenir Bertrand.** Claude ne peut pas créer de fork sous l'organisation `notium`. Dès qu'une dépendance doit être forkée (nouvelle dépendance, ou dépendance existante pas encore copiée), Claude le dit à Bertrand avec le lien du dépôt source, avant de l'utiliser. Un fork peut porter un autre nom que sa source, pour éviter les conflits : utiliser le nom que donne Bertrand, jamais un nom deviné. Règle demandée par Bertrand le 18/12/2026, valable pour Notium BG et pour Notium.
- Les journaux ne contiennent jamais de texte transcrit, de contenu ni de nom de note.
- Les bibliothèques C (libopus, whisper.cpp) se compilent avec `tool/deps/build.sh` puis `source tool/deps/env.sh` ; changer un commit de `tool/deps/deps.lock` est une décision explicite, avec SBOM et `licenses/` à jour.
- Avant de pousser : `gofmt -l $(git ls-files '*.go' ':!vendor')` (aucune sortie), `go vet ./...`, `go test ./...`, `go run ./tool/sbom -check`.
