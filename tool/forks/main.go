// Commande forks : apporte dans les forks de l'organisation notium les
// versions stables publiées par leur source depuis au moins 10 jours.
//
// Règle (demande de Bertrand du 22/12/2026) : une version tout juste publiée
// peut venir d'un compte compromis. On ne prend donc que des versions stables
// (jamais alpha, bêta, rc ni la branche de développement) d'au moins 10 jours.
//
// La date d'un commit ou d'un tag est choisie par celui qui l'envoie : elle ne
// prouve rien. L'âge se compte donc depuis le jour où cette commande a vu le
// tag pour la première fois, noté dans un relevé. Un tag déplacé repart à zéro
// et est signalé ; un tag retiré par la source sort du relevé.
//
// La commande n'exécute aucun code des dépendances, ne touche pas aux branches
// des forks et n'y remplace jamais un tag. Elle ne change pas non plus les
// versions utilisées par Notium et Notium BG : cela reste une décision
// explicite.
//
// Usage (voir .github/workflows/forks.yml) :
//
//	go run ./tool/forks -releve observe.tsv                 # relevé seulement
//	go run ./tool/forks -releve observe.tsv -envoyer        # et envoi dans les forks
//
// L'envoi lit le jeton GitHub dans FORKS_TOKEN.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ageMinimal est l'âge à partir duquel une version peut être prise.
const ageMinimal = 10 * 24 * time.Hour

// Fork est une ligne de forks.tsv. Si Apres n'est pas vide, seules les versions
// plus récentes sont prises.
type Fork struct{ Paquet, Source, Fork, Etiquette, Apres string }

// Tag est un tag de version de la source. Objet est ce que le tag désigne
// (l'objet tag s'il est annoté), Commit le commit au bout.
type Tag struct{ Nom, Version, Objet, Commit string }

// Vue est la première observation d'un tag dans son état actuel.
type Vue struct {
	Objet string
	Le    time.Time
}

// Releve associe « source tag » à sa première observation.
type Releve map[string]Vue

func cle(source, tag string) string { return source + "\t" + tag }

// Options règle un passage. Les adresses sont remplacées dans les tests.
type Options struct {
	Maintenant time.Time
	Envoyer    bool
	URLSource  func(depot string) string
	URLFork    func(depot string) string
	// Epingles est le contenu des fichiers qui figent les versions utilisées.
	Epingles string
}

// Bilan est le résultat d'un passage.
type Bilan struct {
	Lignes  []Ligne
	Alertes []string
}

// Ligne est l'état d'un paquet.
type Ligne struct {
	Fork      Fork
	Retenue   *Tag // plus haute version stable assez ancienne
	Apportee  bool // tag envoyé dans le fork pendant ce passage
	Utilisee  bool // commit déjà figé par Notium ou Notium BG
	EnAttente string
}

func main() {
	config := flag.String("forks", "tool/forks/forks.tsv", "liste des forks")
	releve := flag.String("releve", "", "relevé des premières observations, lu puis réécrit")
	rapport := flag.String("rapport", "", "ajoute le bilan en Markdown à ce fichier (sinon, sortie standard)")
	nouveautes := flag.String("nouveautes", "", "écrit dans ce fichier les versions apportées, s'il y en a")
	envoyer := flag.Bool("envoyer", false, "envoie les versions retenues dans les forks")
	flag.Parse()
	alertes, err := executer(*config, *releve, *rapport, *nouveautes, *envoyer, flag.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, "Erreur :", err)
		os.Exit(1)
	}
	if alertes {
		os.Exit(2)
	}
}

func executer(config, cheminReleve, rapport, nouveautes string, envoyer bool, epingles []string) (bool, error) {
	if cheminReleve == "" {
		return false, errors.New("-releve est obligatoire")
	}
	if envoyer && os.Getenv("FORKS_TOKEN") == "" {
		return false, errors.New("FORKS_TOKEN est vide")
	}
	texte, err := os.ReadFile(config)
	if err != nil {
		return false, err
	}
	forks, err := lireForks(string(texte))
	if err != nil {
		return false, err
	}
	texte, err = os.ReadFile(cheminReleve)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	releve, err := lireReleve(string(texte))
	if err != nil {
		return false, err
	}
	opts := Options{
		Maintenant: time.Now().UTC(),
		Envoyer:    envoyer,
		URLSource:  func(d string) string { return "https://github.com/" + d },
		URLFork:    func(d string) string { return "https://github.com/notium/" + d },
	}
	for _, f := range epingles {
		b, err := os.ReadFile(f)
		if err != nil {
			return false, err
		}
		opts.Epingles += string(b)
	}

	bilan, releve := synchroniser(forks, releve, opts)
	if err := os.WriteFile(cheminReleve, []byte(releve.String()), 0o644); err != nil {
		return false, err
	}
	if rapport == "" {
		fmt.Print(bilan.Markdown())
	} else {
		f, err := os.OpenFile(rapport, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return false, err
		}
		_, err = f.WriteString(bilan.Markdown())
		if err := errors.Join(err, f.Close()); err != nil {
			return false, err
		}
	}
	if n := bilan.Nouveautes(); n != "" && nouveautes != "" {
		if err := os.WriteFile(nouveautes, []byte(n), 0o644); err != nil {
			return false, err
		}
	}
	for _, a := range bilan.Alertes {
		fmt.Fprintln(os.Stderr, "Alerte :", a)
	}
	return len(bilan.Alertes) > 0, nil
}

// synchroniser fait un passage et rend le bilan et le nouveau relevé. Une
// source injoignable garde ses observations et n'arrête pas les autres.
func synchroniser(forks []Fork, avant Releve, opts Options) (Bilan, Releve) {
	var bilan Bilan
	apres := Releve{}
	alerte := func(format string, args ...any) {
		bilan.Alertes = append(bilan.Alertes, fmt.Sprintf(format, args...))
	}
	refs := map[string]map[string]string{} // par adresse, un seul appel par dépôt
	lister := func(url string) (map[string]string, error) {
		if r, ok := refs[url]; ok {
			return r, nil
		}
		r, err := listerTags(url)
		if err == nil {
			refs[url] = r
		}
		return r, err
	}

	for _, f := range forks {
		ligne := Ligne{Fork: f}
		if f.Etiquette == "-" {
			ligne.EnAttente = "pas de tag de version dans la source, suivi à la main"
			bilan.Lignes = append(bilan.Lignes, ligne)
			continue
		}
		distants, err := lister(opts.URLSource(f.Source))
		if err != nil {
			alerte("%s : source %s illisible : %v", f.Paquet, f.Source, err)
			for k, v := range avant {
				source, tag, _ := strings.Cut(k, "\t")
				if _, ok := f.version(tag); ok && source == f.Source {
					apres[k] = v
				}
			}
			ligne.EnAttente = "source illisible"
			bilan.Lignes = append(bilan.Lignes, ligne)
			continue
		}

		stables := f.tagsStables(distants)
		if len(stables) == 0 {
			alerte("%s : aucun tag de la forme %s dans %s", f.Paquet, f.Etiquette, f.Source)
		}
		var jeune *Tag
		for i := range stables { // de la plus haute version à la plus basse
			t := &stables[i]
			k := cle(f.Source, t.Nom)
			vue, connue := avant[k]
			if connue && vue.Objet != t.Objet {
				alerte("%s : le tag %s de %s a été déplacé (%s, puis %s) ; à vérifier avant tout usage",
					f.Paquet, t.Nom, f.Source, court(vue.Objet), court(t.Objet))
			}
			if !connue || vue.Objet != t.Objet {
				vue = Vue{Objet: t.Objet, Le: opts.Maintenant}
			}
			apres[k] = vue
			if ligne.Retenue != nil || (f.Apres != "" && comparer(t.Version, f.Apres) <= 0) {
				continue
			}
			if opts.Maintenant.Sub(vue.Le) >= ageMinimal {
				ligne.Retenue = t
			} else if jeune == nil {
				jeune = t
			}
		}
		if jeune != nil {
			ligne.EnAttente = fmt.Sprintf("%s, vue le %s", jeune.Version, apres[cle(f.Source, jeune.Nom)].Le.Format("02/01/2006"))
		}
		if f.Apres != "" && ligne.Retenue == nil && jeune == nil {
			ligne.EnAttente = "prochaine version stable après " + f.Apres
		}
		if t := ligne.Retenue; t != nil {
			ligne.Utilisee = strings.Contains(opts.Epingles, t.Commit[:12])
			if opts.Envoyer {
				ligne.Apportee, err = apporter(f, *t, lister, opts)
				if err != nil {
					alerte("%s %s : %v", f.Paquet, t.Version, err)
				}
			}
		}
		bilan.Lignes = append(bilan.Lignes, ligne)
	}
	return bilan, apres
}

// apporter envoie le tag dans le fork s'il n'y est pas encore.
func apporter(f Fork, t Tag, lister func(string) (map[string]string, error), opts Options) (bool, error) {
	url := opts.URLFork(f.Fork)
	presents, err := lister(url)
	if err != nil {
		return false, fmt.Errorf("fork %s illisible : %w", f.Fork, err)
	}
	ref := "refs/tags/" + t.Nom
	switch objet := presents[ref]; objet {
	case t.Objet:
		return false, nil
	case "":
	default:
		return false, fmt.Errorf("le fork %s a déjà un tag %s différent (%s au lieu de %s) ; rien n'est remplacé",
			f.Fork, t.Nom, court(objet), court(t.Objet))
	}

	dir, err := os.MkdirTemp("", "forks-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	if _, err := git(dir, "init", "-q", "--bare"); err != nil {
		return false, err
	}
	if _, err := git(dir, "fetch", "-q", "--no-tags", opts.URLSource(f.Source), ref+":"+ref); err != nil {
		return false, err
	}
	// Le tag a pu bouger depuis la lecture de la liste.
	recu, err := git(dir, "rev-parse", ref)
	if err != nil {
		return false, err
	}
	if recu = strings.TrimSpace(recu); recu != t.Objet {
		return false, fmt.Errorf("le tag %s vient d'être déplacé (%s au lieu de %s)", t.Nom, court(recu), court(t.Objet))
	}
	// Sans « + » : git refuse de remplacer un tag existant. Le jeton passe par
	// l'environnement, jamais par la ligne de commande.
	const jeton = `!f() { [ "$1" = get ] && echo username=x-access-token && echo "password=$FORKS_TOKEN"; }; f`
	if _, err := git(dir, "-c", "credential.helper=", "-c", "credential.helper="+jeton, "push", "-q", url, ref+":"+ref); err != nil {
		return false, fmt.Errorf("envoi dans le fork %s refusé : %w", f.Fork, err)
	}
	presents[ref] = t.Objet
	return true, nil
}

// listerTags rend les tags d'un dépôt distant ; « ref^{} » donne le commit
// d'un tag annoté.
func listerTags(url string) (map[string]string, error) {
	sortie, err := git("", "ls-remote", "--tags", url)
	if err != nil {
		return nil, err
	}
	refs := map[string]string{}
	for _, l := range strings.Split(sortie, "\n") {
		if objet, ref, ok := strings.Cut(l, "\t"); ok {
			refs[ref] = objet
		}
	}
	return refs, nil
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git : %w : %s", err, strings.TrimSpace(errs.String()))
	}
	return out.String(), nil
}

// Une version stable est faite de nombres, avec un éventuel numéro de
// construction (+1) : « -rc1 », « -dev.1 » ou « b5907 » n'en sont pas.
var stable = regexp.MustCompile(`^[0-9]+(\.[0-9]+){1,3}(\+[0-9]+)?$`)

// version rend la version stable que désigne un tag du paquet.
func (f Fork) version(tag string) (string, bool) {
	avant, apres, _ := strings.Cut(f.Etiquette, "{version}")
	v, ok := strings.CutPrefix(tag, avant)
	if !ok {
		return "", false
	}
	if v, ok = strings.CutSuffix(v, apres); !ok || !stable.MatchString(v) {
		return "", false
	}
	return v, true
}

// tagsStables rend les versions stables du paquet, la plus haute d'abord.
func (f Fork) tagsStables(refs map[string]string) []Tag {
	var tags []Tag
	for ref, objet := range refs {
		nom := strings.TrimPrefix(ref, "refs/tags/")
		v, ok := f.version(nom)
		if !ok {
			continue
		}
		commit := objet
		if c := refs[ref+"^{}"]; c != "" {
			commit = c
		}
		tags = append(tags, Tag{Nom: nom, Version: v, Objet: objet, Commit: commit})
	}
	sort.Slice(tags, func(i, j int) bool { return comparer(tags[i].Version, tags[j].Version) > 0 })
	return tags
}

func comparer(a, b string) int {
	nombres := func(v string) (n [5]int) {
		base, construction, _ := strings.Cut(v, "+")
		for i, p := range strings.Split(base, ".") {
			n[i], _ = strconv.Atoi(p)
		}
		n[4], _ = strconv.Atoi(construction)
		return n
	}
	x, y := nombres(a), nombres(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] - y[i]
		}
	}
	return strings.Compare(a, b)
}

func lireForks(texte string) ([]Fork, error) {
	var forks []Fork
	err := lireTSV(texte, func(c []string) error {
		if len(c) == 4 {
			c = append(c, "")
		}
		if len(c) != 5 {
			return errors.New("4 ou 5 colonnes attendues")
		}
		if c[4] != "" && !stable.MatchString(c[4]) {
			return fmt.Errorf("version illisible : %s", c[4])
		}
		if c[3] != "-" && strings.Count(c[3], "{version}") != 1 {
			return fmt.Errorf("étiquette sans {version} : %s", c[3])
		}
		forks = append(forks, Fork{c[0], c[1], c[2], c[3], c[4]})
		return nil
	})
	return forks, err
}

func lireReleve(texte string) (Releve, error) {
	r := Releve{}
	err := lireTSV(texte, func(c []string) error {
		if len(c) != 4 {
			return errors.New("4 colonnes attendues")
		}
		le, err := time.Parse(time.RFC3339, c[3])
		r[cle(c[0], c[1])] = Vue{Objet: c[2], Le: le}
		return err
	})
	return r, err
}

func lireTSV(texte string, ligne func([]string) error) error {
	s := bufio.NewScanner(strings.NewReader(texte))
	for n := 1; s.Scan(); n++ {
		if l := s.Text(); l != "" && !strings.HasPrefix(l, "#") {
			if err := ligne(strings.Split(l, "\t")); err != nil {
				return fmt.Errorf("ligne %d : %w", n, err)
			}
		}
	}
	return s.Err()
}

func (r Releve) String() string {
	lignes := make([]string, 0, len(r))
	for k, v := range r {
		lignes = append(lignes, k+"\t"+v.Objet+"\t"+v.Le.Format(time.RFC3339)+"\n")
	}
	sort.Strings(lignes)
	return "# Écrit par tool/forks : ne pas modifier à la main.\n# source\ttag\tobjet\tpremière observation\n" + strings.Join(lignes, "")
}

// Markdown rend le bilan complet, affiché dans le résumé de l'exécution.
func (b Bilan) Markdown() string {
	var s strings.Builder
	s.WriteString("## Synchronisation des forks\n\n")
	for _, a := range b.Alertes {
		fmt.Fprintf(&s, "- ⚠️ %s\n", a)
	}
	s.WriteString("\n| Paquet | Version stable d'au moins 10 jours | Apportée cette fois | Utilisée | En attente |\n|---|---|---|---|---|\n")
	for _, l := range b.Lignes {
		version, utilisee := "aucune pour l'instant", ""
		if l.Retenue != nil {
			version = fmt.Sprintf("%s (`%s`)", l.Retenue.Version, court(l.Retenue.Commit))
			utilisee = ouiNon(l.Utilisee)
		}
		fmt.Fprintf(&s, "| %s | %s | %s | %s | %s |\n", l.Fork.Paquet, version, ouiNon(l.Apportee), utilisee, l.EnAttente)
	}
	return s.String()
}

// Nouveautes rend la liste des versions apportées que Notium et Notium BG
// n'utilisent pas encore, vide s'il n'y en a pas.
func (b Bilan) Nouveautes() string {
	var s strings.Builder
	for _, l := range b.Lignes {
		if l.Apportee && !l.Utilisee {
			fmt.Fprintf(&s, "- **%s %s** : [`%s`](https://github.com/notium/%s/tree/%s)\n",
				l.Fork.Paquet, l.Retenue.Version, l.Retenue.Commit, l.Fork.Fork, l.Retenue.Commit)
		}
	}
	return s.String()
}

func ouiNon(b bool) string {
	if b {
		return "oui"
	}
	return "non"
}

func court(objet string) string { return objet[:min(len(objet), 12)] }
