// Package github dialogue avec GitHub pour relier un espace de notes : code à
// saisir par la personne, liste de ses espaces, dépôt d'une clé. Il passe par
// l'enregistrement « Notium » chez GitHub (GitHub App) et son parcours par
// code (device flow), le même que l'application Notium : aucun secret n'est
// dans le programme.
//
// L'accès au compte ne vit que dans [Account], en mémoire : il n'est jamais
// écrit, ni sur le disque, ni dans un message d'erreur (CA-BG-15).
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// ClientID désigne l'enregistrement « Notium » chez GitHub. Il est public.
	ClientID = "Iv23liaZQ3JBsSrkAfPh"
	// SpaceName est le nom de l'espace que Notium crée.
	SpaceName = "notium-notes"
	// InstallPage est la page où permettre à Notium d'accéder à ses espaces.
	InstallPage = "https://github.com/apps/notium/installations/new"

	timeout = 30 * time.Second
	// perPage est le plus grand nombre d'éléments que GitHub rend à la fois ;
	// maxPages arrête une liste sans fin.
	perPage  = 100
	maxPages = 50
	// maxAnswer borne une réponse : la liste des fichiers d'un gros espace fait
	// quelques Mo.
	maxAnswer = 32 << 20
)

// API ouvre l'accès au compte d'une personne.
type API interface {
	// RequestCode demande un code à saisir sur GitHub.
	RequestCode(context.Context) (Code, error)
	// CheckCode dit si le code a été accepté. Il ne s'appelle pas plus souvent
	// que [Code.Interval].
	CheckCode(context.Context, Code) (Answer, error)
}

// Account est l'accès au compte d'une personne.
type Account interface {
	// Login rend le nom du compte.
	Login(context.Context) (string, error)
	// Spaces rend les espaces du compte où la personne peut déposer une clé.
	// installed est faux si Notium n'est pas encore autorisé sur le compte.
	Spaces(context.Context) (list []Space, installed bool, err error)
	// Recognized dit si l'espace est vide ou contient des notes Notium.
	Recognized(context.Context, Space) (bool, error)
	// AddKey permet à la clé [public] de lire et d'écrire dans l'espace, et
	// dans lui seul.
	AddKey(ctx context.Context, s Space, title, public string) (KeyResult, error)
	// Forget oublie l'accès : tout appel suivant échoue.
	Forget()
}

// Code est le code que la personne saisit à l'adresse Page.
type Code struct {
	User     string
	Page     string
	Interval time.Duration
	// device est secret : il s'échange contre l'accès au compte.
	device string
}

// String évite d'écrire le code secret par mégarde.
func (Code) String() string { return "code GitHub" }

// State dit où en est un code.
type State int

const (
	Pending  State = iota // pas encore saisi
	SlowDown              // de même ; GitHub demande 5 secondes de plus entre deux questions
	Expired               // trop tard, il en faut un autre
	Refused               // la personne a refusé
	Accepted              // Answer.Account est rempli
)

// Answer est la réponse de GitHub à [API.CheckCode].
type Answer struct {
	State   State
	Account Account
}

// Space est un dépôt du compte.
type Space struct {
	Owner, Name string
	Private     bool
	Archived    bool

	branch string
}

// Address est l'adresse SSH de l'espace, telle que GitHub la donne à copier.
func (s Space) Address() string { return "git@github.com:" + s.Owner + "/" + s.Name + ".git" }

func (s Space) path() string {
	return "/repos/" + url.PathEscape(s.Owner) + "/" + url.PathEscape(s.Name)
}

// KeyResult est le résultat de [Account.AddKey].
type KeyResult int

const (
	KeyAdded KeyResult = iota
	// KeyPresent : elle y était déjà, avec le droit d'écriture.
	KeyPresent
	// KeyUsedElsewhere : GitHub refuse la même clé sur deux dépôts.
	KeyUsedElsewhere
)

// Failure est une réponse inattendue de GitHub, ou l'absence de réponse. Elle ne
// contient ni compte, ni espace, ni accès.
type Failure struct {
	Step   string // l'appel en cause, en mots fixes
	Status int    // code HTTP, ou 0 sans réponse
}

func (f *Failure) Error() string {
	if f.Status == 0 {
		return "GitHub, " + f.Step + " : pas de réponse"
	}
	return fmt.Sprintf("GitHub, %s : code %d", f.Step, f.Status)
}

// Client parle à GitHub en HTTPS.
type Client struct {
	// Web et API sont les adresses de GitHub ; remplacées dans les tests.
	Web, API string
	http     *http.Client
}

// New prépare le dialogue avec GitHub.
func New() *Client {
	return &Client{Web: "https://github.com", API: "https://api.github.com", http: &http.Client{
		Timeout: timeout,
		// L'accès au compte ne part jamais vers un autre serveur.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// send envoie une demande et lit la réponse JSON dans [answer]. Une réponse qui
// n'est pas du JSON laisse [answer] vide.
func (c *Client) send(ctx context.Context, step, method, address, token string, body, answer any) (int, error) {
	var content io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, &Failure{Step: step}
		}
		content = bytes.NewReader(data)
	}
	r, err := http.NewRequestWithContext(ctx, method, address, content)
	if err != nil {
		return 0, &Failure{Step: step}
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set("User-Agent", "Notium")
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	}
	// L'erreur d'origine contient l'adresse, donc le nom du compte.
	response, err := c.http.Do(r)
	if err != nil {
		return 0, &Failure{Step: step}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return 0, &Failure{Step: step}
	}
	_ = json.Unmarshal(data, answer)
	return response.StatusCode, nil
}

// RequestCode demande un code à saisir sur GitHub.
func (c *Client) RequestCode(ctx context.Context) (Code, error) {
	const step = "demande du code"
	var a struct {
		Device   string `json:"device_code"`
		User     string `json:"user_code"`
		Page     string `json:"verification_uri"`
		Interval int    `json:"interval"`
	}
	status, err := c.send(ctx, step, http.MethodPost, c.Web+"/login/device/code", "", map[string]string{"client_id": ClientID}, &a)
	if err != nil {
		return Code{}, err
	}
	if status != http.StatusOK || a.Device == "" || a.User == "" || !strings.HasPrefix(a.Page, "https://") {
		return Code{}, &Failure{step, status}
	}
	if a.Interval <= 0 {
		a.Interval = 5
	}
	return Code{User: a.User, Page: a.Page, Interval: time.Duration(a.Interval) * time.Second, device: a.Device}, nil
}

// CheckCode demande si le code a été accepté.
func (c *Client) CheckCode(ctx context.Context, code Code) (Answer, error) {
	const step = "accord de la personne"
	var a struct {
		Token string `json:"access_token"`
		Error string `json:"error"`
	}
	status, err := c.send(ctx, step, http.MethodPost, c.Web+"/login/oauth/access_token", "", map[string]string{
		"client_id": ClientID, "device_code": code.device,
		"grant_type": "urn:ietf:params:oauth:grant-type:device_code",
	}, &a)
	if err != nil {
		return Answer{}, err
	}
	if a.Token != "" {
		return Answer{Accepted, &account{client: c, token: a.Token}}, nil
	}
	switch a.Error {
	case "authorization_pending":
		return Answer{State: Pending}, nil
	case "slow_down":
		return Answer{State: SlowDown}, nil
	case "expired_token":
		return Answer{State: Expired}, nil
	case "access_denied":
		return Answer{State: Refused}, nil
	}
	return Answer{}, &Failure{step, status}
}

type account struct {
	client *Client

	mu    sync.Mutex
	token string // vide une fois oublié
	login string
}

// String évite d'écrire l'accès par mégarde.
func (*account) String() string   { return "compte GitHub" }
func (*account) GoString() string { return "compte GitHub" }

func (a *account) Forget() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.token = ""
}

func (a *account) call(ctx context.Context, step, method, path string, body, answer any) (int, error) {
	a.mu.Lock()
	token := a.token
	a.mu.Unlock()
	if token == "" {
		return 0, &Failure{Step: step}
	}
	return a.client.send(ctx, step, method, a.client.API+path, token, body, answer)
}

func (a *account) get(ctx context.Context, step, path string, answer any) error {
	status, err := a.call(ctx, step, http.MethodGet, path, nil, answer)
	if err == nil && status != http.StatusOK {
		err = &Failure{step, status}
	}
	return err
}

func (a *account) Login(ctx context.Context) (string, error) {
	const step = "nom du compte"
	a.mu.Lock()
	login := a.login
	a.mu.Unlock()
	if login != "" {
		return login, nil
	}
	var user struct {
		Login string `json:"login"`
	}
	if err := a.get(ctx, step, "/user", &user); err != nil {
		return "", err
	}
	if user.Login == "" {
		return "", &Failure{step, http.StatusOK}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.login = user.Login
	return user.Login, nil
}

func (a *account) Spaces(ctx context.Context) ([]Space, bool, error) {
	login, err := a.Login(ctx)
	if err != nil {
		return nil, false, err
	}
	type installation struct {
		ID        int64   `json:"id"`
		Suspended *string `json:"suspended_at"`
		Account   struct {
			Login string `json:"login"`
		} `json:"account"`
	}
	var active []installation
	installed := false
	for page := 1; page <= maxPages; page++ {
		var answer struct {
			List []installation `json:"installations"`
		}
		if err := a.get(ctx, "autorisations", fmt.Sprintf("/user/installations?per_page=%d&page=%d", perPage, page), &answer); err != nil {
			return nil, false, err
		}
		for _, one := range answer.List {
			if one.Suspended == nil {
				active = append(active, one)
				// Une organisation ne suffit pas : Notium crée l'espace dans le
				// compte de la personne.
				installed = installed || strings.EqualFold(one.Account.Login, login)
			}
		}
		if len(answer.List) < perPage {
			break
		}
	}
	if !installed {
		return nil, false, nil
	}
	var list []Space
	for _, one := range active {
		spaces, err := a.spacesOf(ctx, one.ID)
		if err != nil {
			return nil, false, err
		}
		list = append(list, spaces...)
	}
	// L'espace créé par Notium d'abord, puis par nom.
	slices.SortStableFunc(list, func(x, y Space) int {
		if mx, my := x.madeBy(login), y.madeBy(login); mx != my {
			if mx {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	})
	return list, true, nil
}

func (s Space) madeBy(login string) bool {
	return s.Name == SpaceName && strings.EqualFold(s.Owner, login)
}

// MadeByNotium rend l'espace créé par Notium dans le compte [login], ou nil.
func MadeByNotium(list []Space, login string) *Space {
	for i := range list {
		if list[i].madeBy(login) {
			return &list[i]
		}
	}
	return nil
}

func (a *account) spacesOf(ctx context.Context, installation int64) ([]Space, error) {
	var list []Space
	for page := 1; page <= maxPages; page++ {
		var answer struct {
			List []struct {
				Name  string `json:"name"`
				Owner struct {
					Login string `json:"login"`
				} `json:"owner"`
				Private     bool   `json:"private"`
				Archived    bool   `json:"archived"`
				Branch      string `json:"default_branch"`
				Permissions *struct {
					Admin bool `json:"admin"`
				} `json:"permissions"`
			} `json:"repositories"`
		}
		path := fmt.Sprintf("/user/installations/%d/repositories?per_page=%d&page=%d", installation, perPage, page)
		if err := a.get(ctx, "liste des espaces", path, &answer); err != nil {
			return nil, err
		}
		for _, r := range answer.List {
			// Sans être administrateur, on ne peut pas y déposer de clé.
			if r.Name == "" || r.Owner.Login == "" || r.Permissions != nil && !r.Permissions.Admin {
				continue
			}
			list = append(list, Space{Owner: r.Owner.Login, Name: r.Name, Private: r.Private, Archived: r.Archived, branch: r.Branch})
		}
		if len(answer.List) < perPage {
			break
		}
	}
	return list, nil
}

func (a *account) Recognized(ctx context.Context, s Space) (bool, error) {
	const step = "contenu de l'espace"
	// 404 : rien n'y a jamais été envoyé.
	status, err := a.call(ctx, step, http.MethodGet, s.path()+"/contents/", nil, &struct{}{})
	switch {
	case err != nil:
		return false, err
	case status == http.StatusNotFound:
		return true, nil
	case status != http.StatusOK || s.branch == "":
		return false, &Failure{step, status}
	}
	var tree struct {
		List []struct {
			Type string `json:"type"`
			Path string `json:"path"`
		} `json:"tree"`
	}
	if err := a.get(ctx, step, s.path()+"/git/trees/"+url.PathEscape(s.branch)+"?recursive=1", &tree); err != nil {
		return false, err
	}
	var files []string
	for _, f := range tree.List {
		if f.Type == "blob" {
			files = append(files, f.Path)
		}
	}
	return isNotiumSpace(files), nil
}

var noteName = regexp.MustCompile(`^\d{8}_\d{6}_\d{6}\.md$`)

// isNotiumSpace dit si un espace qui contient [files] est celui de notes
// Notium : au moins une note ou un dossier de Notium, ou seulement des fichiers
// cachés. Même règle que dans Notium (github_client.dart).
func isNotiumSpace(files []string) bool {
	hidden := true
	for _, file := range files {
		parts := strings.Split(file, "/")
		if noteName.MatchString(parts[len(parts)-1]) || slices.Contains([]string{".notium_img", ".notium_voice", ".trash"}, parts[0]) {
			return true
		}
		hidden = hidden && slices.ContainsFunc(parts, func(p string) bool { return strings.HasPrefix(p, ".") })
	}
	return hidden
}

func (a *account) AddKey(ctx context.Context, s Space, title, public string) (KeyResult, error) {
	const step = "dépôt de la clé"
	key := bareKey(public)
	var keys []struct {
		Key      string `json:"key"`
		ReadOnly bool   `json:"read_only"`
	}
	if err := a.get(ctx, step, fmt.Sprintf("%s/keys?per_page=%d", s.path(), perPage), &keys); err != nil {
		return 0, err
	}
	for _, k := range keys {
		if bareKey(k.Key) == key && !k.ReadOnly {
			return KeyPresent, nil
		}
	}
	var refusal json.RawMessage
	status, err := a.call(ctx, step, http.MethodPost, s.path()+"/keys", map[string]any{"title": title, "key": key, "read_only": false}, &refusal)
	switch {
	case err != nil:
		return 0, err
	case status == http.StatusCreated:
		return KeyAdded, nil
	case status == http.StatusUnprocessableEntity && strings.Contains(string(refusal), "already in use"):
		return KeyUsedElsewhere, nil
	}
	return 0, &Failure{step, status}
}

// bareKey retire le commentaire d'une clé publique : GitHub ne le garde pas.
func bareKey(public string) string {
	fields := strings.Fields(public)
	return strings.Join(fields[:min(2, len(fields))], " ")
}

var address = regexp.MustCompile(`^git@github\.com:([\w.-]+)/([\w.-]+?)(?:\.git)?$`)

// KeysPage rend la page où gérer les clés de l'espace d'adresse SSH [ssh], ou ""
// s'il n'est pas chez GitHub.
func KeysPage(ssh string) string {
	m := address.FindStringSubmatch(ssh)
	if m == nil {
		return ""
	}
	return "https://github.com/" + m[1] + "/" + m[2] + "/settings/keys"
}
