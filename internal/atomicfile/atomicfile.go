// Package atomicfile écrit un fichier d'un seul coup : un fichier temporaire
// dans le même dossier, synchronisé sur le disque, puis renommé. Un arrêt
// brutal laisse l'ancien contenu ou le nouveau, jamais un mélange.
package atomicfile

import (
	"os"
	"path/filepath"
	"time"
)

// Write remplace [path] par [data].
func Write(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // Sans effet après le renommage.
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return Rename(tmp, path)
}

// Rename renomme [from] en [to]. Sous Windows, un fichier qu'un autre
// programme est en train de lire (la fenêtre de suivi, un antivirus) refuse
// un instant d'être remplacé : l'opération est alors réessayée.
func Rename(from, to string) error {
	return retry(func() error { return os.Rename(from, to) })
}

// Read lit [path], écrit par [Write], en réessayant de même s'il est en
// train d'être remplacé.
func Read(path string) ([]byte, error) {
	var data []byte
	err := retry(func() (err error) {
		data, err = os.ReadFile(path)
		return err
	})
	return data, err
}

// retryFor borne les nouveaux essais.
const retryFor = 2 * time.Second

func retry(do func() error) error {
	deadline := time.Now().Add(retryFor)
	for wait := time.Millisecond; ; wait = min(2*wait, 50*time.Millisecond) {
		err := do()
		if err == nil || !busy(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(wait)
	}
}
