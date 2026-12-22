package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var jour0 = time.Date(2026, 12, 28, 5, 0, 0, 0, time.UTC)

func jour(n int) time.Time { return jour0.AddDate(0, 0, n) }

// banc est une source et un fork locaux, avec un relevé gardé d'un passage à
// l'autre.
type banc struct {
	t       *testing.T
	travail string
	source  string
	fork    string
	releve  Releve
	envoyer bool
	config  Fork
}

func nouveauBanc(t *testing.T) *banc {
	t.Helper()
	// Indépendant de la configuration git du poste.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	for _, r := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+r+"_NAME", "Test")
		t.Setenv("GIT_"+r+"_EMAIL", "test@example.invalid")
		// Dates falsifiées : tout prétend dater de 2020.
		t.Setenv("GIT_"+r+"_DATE", "2020-01-01T00:00:00Z")
	}
	dir := t.TempDir()
	b := &banc{
		t: t, travail: filepath.Join(dir, "travail"), source: filepath.Join(dir, "source"),
		fork: filepath.Join(dir, "fork"), releve: Releve{}, envoyer: true,
		config: Fork{Paquet: "paquet", Source: "amont/paquet", Fork: "paquet", Etiquette: "v{version}"},
	}
	b.git("", "init", "-q", b.travail)
	b.git("", "init", "-q", "--bare", b.source)
	b.git("", "init", "-q", "--bare", b.fork)
	return b
}

func (b *banc) git(dir string, args ...string) string {
	b.t.Helper()
	s, err := git(dir, args...)
	if err != nil {
		b.t.Fatal(err)
	}
	return strings.TrimSpace(s)
}

// publier pose le tag sur un nouveau commit de la source, en le déplaçant
// s'il existe, et rend le commit.
func (b *banc) publier(tag string) string {
	b.t.Helper()
	b.git(b.travail, "commit", "-q", "--allow-empty", "-m", tag)
	b.git(b.travail, "tag", "-f", "-a", "-m", tag, tag)
	b.git(b.travail, "push", "-q", "-f", b.source, "refs/tags/"+tag)
	return b.git(b.travail, "rev-parse", "HEAD")
}

func (b *banc) passage(le time.Time) Bilan {
	b.t.Helper()
	local := func(chemin string) func(string) string { return func(string) string { return chemin } }
	bilan, releve := synchroniser([]Fork{b.config}, b.releve, Options{
		Maintenant: le, Envoyer: b.envoyer, URLSource: local(b.source), URLFork: local(b.fork),
	})
	// Le relevé passe par son fichier, comme dans le workflow.
	relu, err := lireReleve(releve.String())
	if err != nil {
		b.t.Fatal(err)
	}
	b.releve = relu
	return bilan
}

func (b *banc) tagsDuFork() string {
	b.t.Helper()
	return strings.ReplaceAll(b.git(b.fork, "tag", "--sort=version:refname"), "\n", " ")
}

func (b *banc) verifier(bilan Bilan, tags string, alertes int) {
	b.t.Helper()
	if got := b.tagsDuFork(); got != tags {
		b.t.Errorf("tags du fork : %q, attendu %q", got, tags)
	}
	if len(bilan.Alertes) != alertes {
		b.t.Errorf("alertes : %q, attendu %d", bilan.Alertes, alertes)
	}
}

func TestVersionPriseApresDixJoursMalgreUneDateFalsifiee(t *testing.T) {
	b := nouveauBanc(t)
	commit := b.publier("v1.0.0")
	b.verifier(b.passage(jour(0)), "", 0)
	b.verifier(b.passage(jour(10).Add(-time.Second)), "", 0)
	bilan := b.passage(jour(10))
	b.verifier(bilan, "v1.0.0", 0)
	if l := bilan.Lignes[0]; !l.Apportee || l.Retenue.Commit != commit {
		t.Errorf("ligne : %+v", l)
	}
	if !strings.Contains(bilan.Nouveautes(), commit) {
		t.Errorf("nouveautés : %q", bilan.Nouveautes())
	}
	// Déjà présente : rien à refaire ni à annoncer.
	bilan = b.passage(jour(17))
	b.verifier(bilan, "v1.0.0", 0)
	if bilan.Nouveautes() != "" {
		t.Errorf("nouveautés répétées : %q", bilan.Nouveautes())
	}
}

func TestVersionTropJeuneLaisseLaPlaceALaPrecedente(t *testing.T) {
	b := nouveauBanc(t)
	b.publier("v1.9.0")
	b.passage(jour(0))
	b.publier("v1.10.0")
	bilan := b.passage(jour(14))
	b.verifier(bilan, "v1.9.0", 0)
	if got := bilan.Lignes[0].EnAttente; got != "1.10.0, vue le 11/01/2027" {
		t.Errorf("en attente : %q", got)
	}
	b.verifier(b.passage(jour(28)), "v1.9.0 v1.10.0", 0)
}

func TestVersionRetireeParLaSourceNEstJamaisPrise(t *testing.T) {
	b := nouveauBanc(t)
	b.publier("v1.0.0")
	b.publier("v6.6.6")
	b.passage(jour(0))
	b.git(b.source, "tag", "-d", "v6.6.6")
	b.verifier(b.passage(jour(14)), "v1.0.0", 0)
	// Republiée, elle repart à zéro.
	b.publier("v6.6.6")
	b.verifier(b.passage(jour(21)), "v1.0.0", 0)
}

func TestTagDeplaceRepartAZeroEtEstSignale(t *testing.T) {
	b := nouveauBanc(t)
	b.publier("v1.0.0")
	b.passage(jour(0))
	b.publier("v1.0.0")
	b.verifier(b.passage(jour(14)), "", 1)
	b.verifier(b.passage(jour(21)), "", 0)
	b.verifier(b.passage(jour(28)), "v1.0.0", 0)
}

func TestTagDuForkJamaisRemplace(t *testing.T) {
	b := nouveauBanc(t)
	b.publier("v1.0.0")
	b.passage(jour(0))
	b.passage(jour(14))
	avant := b.git(b.fork, "rev-parse", "v1.0.0")
	b.publier("v1.0.0")
	b.passage(jour(21))
	b.verifier(b.passage(jour(35)), "v1.0.0", 1)
	if apres := b.git(b.fork, "rev-parse", "v1.0.0"); apres != avant {
		t.Errorf("tag du fork remplacé : %s puis %s", avant, apres)
	}
}

func TestSansEnvoiLeForkNeChangePas(t *testing.T) {
	b := nouveauBanc(t)
	b.envoyer = false
	b.publier("v1.0.0")
	b.passage(jour(0))
	bilan := b.passage(jour(14))
	b.verifier(bilan, "", 0)
	if bilan.Lignes[0].Retenue == nil {
		t.Error("version non retenue")
	}
}

func TestSourceIllisibleGardeLesObservations(t *testing.T) {
	b := nouveauBanc(t)
	b.publier("v1.0.0")
	b.passage(jour(0))
	source := b.source
	b.source += "-absente"
	b.verifier(b.passage(jour(7)), "", 1)
	b.source = source
	b.verifier(b.passage(jour(14)), "v1.0.0", 0)
}

// Signalé le 22/12/2026 : opus 1.6.1 et whisper.cpp 1.9.6, plus anciennes que
// les commits utilisés, auraient été proposées.
func TestVersionPlusAncienneQueLeCommitUtiliseNonProposee20261222(t *testing.T) {
	b := nouveauBanc(t)
	b.config.Apres = "1.6.1"
	b.publier("v1.6.0")
	b.publier("v1.6.1")
	b.passage(jour(0))
	bilan := b.passage(jour(14))
	b.verifier(bilan, "", 0)
	if l := bilan.Lignes[0]; l.Retenue != nil || l.EnAttente != "prochaine version stable après 1.6.1" {
		t.Errorf("ligne : %+v", l)
	}
	b.publier("v1.7.0")
	b.verifier(b.passage(jour(21)), "", 0)
	b.verifier(b.passage(jour(35)), "v1.7.0", 0)
}

// Décision de Bertrand du 22/12/2026, dans la liste réelle.
func TestOpusEtWhisperAttendentLaProchaineVersionStable20261222(t *testing.T) {
	texte, err := os.ReadFile("forks.tsv")
	if err != nil {
		t.Fatal(err)
	}
	forks, err := lireForks(string(texte))
	if err != nil {
		t.Fatal(err)
	}
	apres := map[string]string{}
	for _, f := range forks {
		apres[f.Paquet] = f.Apres
	}
	if apres["opus"] != "1.6.1" || apres["whisper.cpp"] != "1.9.6" {
		t.Errorf("opus après %q, whisper.cpp après %q", apres["opus"], apres["whisper.cpp"])
	}
}

func TestSeulesLesVersionsStablesDuPaquetComptent(t *testing.T) {
	refs := map[string]string{}
	for _, nom := range []string{
		"path-v1.9.1", "path-v1.10.0", "path-v2.0.0-rc1", "path-v2.0.0-dev.1", "path-v1.10.0+1",
		"path_provider-v9.0.0", "v8.0.0", "b5907", "path-vnext",
	} {
		refs["refs/tags/"+nom] = "x"
	}
	var got []string
	for _, tag := range (Fork{Etiquette: "path-v{version}"}).tagsStables(refs) {
		got = append(got, tag.Version)
	}
	if s := strings.Join(got, " "); s != "1.10.0+1 1.10.0 1.9.1" {
		t.Errorf("versions : %s", s)
	}
}

// Chaque fork utilisé par Notium BG est dans la liste synchronisée.
func TestForksDeNotiumBGSynchronises(t *testing.T) {
	lire := func(chemin string) string {
		b, err := os.ReadFile(chemin)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	forks, err := lireForks(lire("forks.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	connus := map[string]bool{}
	for _, f := range forks {
		connus[f.Fork] = true
	}
	for _, texte := range []string{lire("../../go.mod"), lire("../deps/deps.lock")} {
		for _, morceau := range strings.Split(texte, "github.com/notium/")[1:] {
			nom := strings.FieldsFunc(morceau, func(r rune) bool { return strings.ContainsRune("/ \t\n", r) })[0]
			if nom != "notium-bg" && !connus[nom] {
				t.Errorf("fork %s absent de forks.tsv", nom)
			}
		}
	}
}
