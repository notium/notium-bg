// Package voicenotes lit et écrit, dans le dépôt des notes, ce qui concerne
// les enregistrements vocaux de Notium :
//
//   - la ligne `{{Voice}}({{notium_voice}}/AAAA/MM/JJ/<nom>.ogg)` d'une note
//     (format de Notium 1.0.0, lib/core/notes/note_voices.dart) ;
//   - le fichier de transcription `<nom>.transcript.json`, à côté de l'audio,
//     preuve que l'enregistrement a été transcrit ;
//   - la citation insérée sous la ligne `{{Voice}}`.
package voicenotes

import (
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	// Folder est le dossier caché des enregistrements, à la racine du dépôt.
	Folder = ".notium_voice"
	// Keyword est le mot-clé écrit à la place de Folder dans les notes.
	Keyword = "{{notium_voice}}"
	// Marker précède le chemin de l'enregistrement.
	Marker = "{{Voice}}"
	// TranscriptSuffix termine le nom du fichier de transcription.
	TranscriptSuffix = ".transcript.json"
)

// link est l'expression de Notium : `{{Voice}}(…)` dont la cible contient le
// mot-clé. Groupe 1 : la cible.
var link = regexp.MustCompile(regexp.QuoteMeta(Marker) + `\(\s*([^)\s]*` + regexp.QuoteMeta(Keyword) + `[^)\s]*)\s*\)`)

// Ref est un enregistrement cité par une note.
type Ref struct {
	Note  string // chemin de la note, relatif au dépôt, séparateur /
	Voice string // chemin de l'enregistrement, relatif au dépôt
}

// TranscriptPath rend le chemin du fichier de transcription de [voice].
func TranscriptPath(voice string) string {
	return strings.TrimSuffix(voice, path.Ext(voice)) + TranscriptSuffix
}

// resolve rend le chemin, relatif au dépôt, de la cible [target], ou "" si
// elle sortirait de .notium_voice (traversée de répertoire).
func resolve(target string) string {
	if t, err := url.PathUnescape(target); err == nil {
		target = t
	}
	p := path.Clean(strings.ReplaceAll(target, Keyword, Folder))
	if !strings.HasPrefix(p, Folder+"/") {
		return ""
	}
	return p
}

// VoicesIn rend les enregistrements que cite [text], dans l'ordre, sans
// doublon.
func VoicesIn(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range link.FindAllStringSubmatch(text, -1) {
		if p := resolve(m[1]); p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// Scan rend les enregistrements cités par les notes de [root] qui existent
// et n'ont pas encore de fichier de transcription. Les dossiers cachés
// (.git, .trash, .notium_img…) ne sont pas parcourus : une note dans la
// corbeille n'est pas transcrite.
func Scan(root string) ([]Ref, error) {
	var refs []Ref
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || filepath.Ext(d.Name()) != ".md" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		for _, v := range VoicesIn(string(data)) {
			if !isFile(filepath.Join(root, filepath.FromSlash(v))) {
				continue
			}
			if isFile(filepath.Join(root, filepath.FromSlash(TranscriptPath(v)))) {
				continue
			}
			refs = append(refs, Ref{Note: filepath.ToSlash(rel), Voice: v})
		}
		return nil
	})
	sort.Slice(refs, func(a, b int) bool {
		if refs[a].Voice != refs[b].Voice {
			return refs[a].Voice < refs[b].Voice
		}
		return refs[a].Note < refs[b].Note
	})
	return refs, err
}

func isFile(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.Mode().IsRegular()
}

// Insert ajoute [quote] en citation Markdown juste sous chaque ligne de
// [text] qui cite [voice]. Aucune ligne existante n'est modifiée ni retirée
// (CA-BG-3) : seules des lignes sont ajoutées. Une ligne vide suit la
// citation quand la ligne suivante n'est pas vide, pour qu'elle ne s'y
// rattache pas. Rend le texte et le nombre de citations insérées.
func Insert(text, voice, quote string) (string, int) {
	quote = strings.TrimSpace(quote)
	if quote == "" {
		return text, 0
	}
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	var block strings.Builder
	for _, line := range strings.Split(quote, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			block.WriteString(">" + eol)
		} else {
			block.WriteString("> " + line + eol)
		}
	}

	lines := strings.SplitAfter(text, "\n")
	var out strings.Builder
	n := 0
	for i, line := range lines {
		out.WriteString(line)
		cites := false
		for _, m := range link.FindAllStringSubmatch(line, -1) {
			if resolve(m[1]) == voice {
				cites = true
			}
		}
		if !cites {
			continue
		}
		if !strings.HasSuffix(line, "\n") {
			out.WriteString(eol) // Dernière ligne sans fin de ligne.
		}
		out.WriteString(block.String())
		if i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
			out.WriteString(eol)
		}
		n++
	}
	return out.String(), n
}
