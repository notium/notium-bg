// Commande sbom : régénère SBOM.csv à la racine du dépôt, ou vérifie qu'il
// est à jour avec -check (spécification §9.1, D-36, D-37).
//
// Usage, à la racine du dépôt :
//
//	go run ./tool/sbom          # réécrit SBOM.csv
//	go run ./tool/sbom -check   # échoue si SBOM.csv ou licenses/ est en retard
//
// Règles :
//   - Les modules Go embarqués sont ceux qui entrent dans l'exécutable
//     (go list -deps ./cmd/...), directs et transitifs.
//   - La licence de chaque module est lue dans tool/sbom/licenses.csv, tenu à
//     la main : une licence n'entre dans ce fichier qu'après revue
//     (compatibilité avec la CeCILL v2.1). Un module absent arrête la
//     commande.
//   - Les bibliothèques C compilées depuis les copies de l'organisation sont
//     lues dans tool/deps/deps.lock (nom, version, licence).
//   - Les autres ressources qui ne sont pas des modules Go (modèle de
//     transcription embarqué…) sont listées dans tool/sbom/extra_resources.csv.
//   - Chaque licence citée doit avoir son texte dans licenses/<SPDX>.txt.
package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Entry est une ligne du SBOM.
type Entry struct{ Name, Version, License string }

func main() {
	check := flag.Bool("check", false, "vérifie SBOM.csv au lieu de le réécrire")
	flag.Parse()
	if err := run(".", *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(root string, check bool) error {
	modules, err := embeddedModules(root)
	if err != nil {
		return err
	}
	want, err := build(root, modules)
	if err != nil {
		return err
	}
	path := filepath.Join(root, "SBOM.csv")
	if !check {
		return os.WriteFile(path, want, 0o644)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return errors.New("SBOM.csv n'est plus à jour : lancez go run ./tool/sbom")
	}
	return nil
}

// embeddedModules rend les modules (hors module principal et bibliothèque
// standard) dont un paquet entre dans l'exécutable.
func embeddedModules(root string) ([]Entry, error) {
	cmd := exec.Command("go", "list", "-deps", "-json=Module", "./cmd/...")
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list : %w", err)
	}
	seen := map[string]Entry{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var pkg struct {
			Module *struct {
				Path, Version string
				Main          bool
			}
		}
		if err := dec.Decode(&pkg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if m := pkg.Module; m != nil && !m.Main {
			seen[m.Path] = Entry{Name: m.Path, Version: m.Version}
		}
	}
	var modules []Entry
	for _, e := range seen {
		modules = append(modules, e)
	}
	return modules, nil
}

// build rend le contenu attendu de SBOM.csv.
func build(root string, modules []Entry) ([]byte, error) {
	licenses, err := readCSV(filepath.Join(root, "tool", "sbom", "licenses.csv"), 2)
	if err != nil {
		return nil, err
	}
	reviewed := map[string]string{}
	for _, r := range licenses {
		reviewed[r[0]] = r[1]
	}
	extras, err := readCSV(filepath.Join(root, "tool", "sbom", "extra_resources.csv"), 3)
	if err != nil {
		return nil, err
	}

	var entries []Entry
	var unknown []string
	for _, m := range modules {
		license, ok := reviewed[m.Name]
		if !ok {
			unknown = append(unknown, m.Name+" "+m.Version)
			continue
		}
		entries = append(entries, Entry{m.Name, m.Version, license})
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("licence non revue, à ajouter dans tool/sbom/licenses.csv après revue :\n  - %s",
			strings.Join(unknown, "\n  - "))
	}
	for _, r := range extras {
		entries = append(entries, Entry{r[0], r[1], r[2]})
	}
	native, err := readLock(filepath.Join(root, "tool", "deps", "deps.lock"))
	if err != nil {
		return nil, err
	}
	entries = append(entries, native...)
	sort.Slice(entries, func(a, b int) bool {
		return strings.ToLower(entries[a].Name) < strings.ToLower(entries[b].Name)
	})

	var missing []string
	for _, e := range entries {
		text := filepath.Join(root, "licenses", e.License+".txt")
		if _, err := os.Stat(text); err != nil {
			missing = append(missing, text)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("texte de licence manquant :\n  - %s", strings.Join(missing, "\n  - "))
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"name", "version", "license"})
	for _, e := range entries {
		_ = w.Write([]string{e.Name, e.Version, e.License})
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// readLock lit tool/deps/deps.lock : nom, dépôt, commit, version, licence,
// séparés par des tabulations. Un fichier absent ne cite aucune bibliothèque.
func readLock(path string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for i, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) != 5 {
			return nil, fmt.Errorf("%s:%d : 5 colonnes attendues", path, i+1)
		}
		entries = append(entries, Entry{cols[0], cols[3], cols[4]})
	}
	return entries, nil
}

// readCSV lit un fichier CSV avec en-tête ; les lignes commençant par # sont
// des commentaires.
func readCSV(path string, fields int) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comment = '#'
	r.FieldsPerRecord = fields
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s : %w", path, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s : en-tête manquant", path)
	}
	return rows[1:], nil
}
