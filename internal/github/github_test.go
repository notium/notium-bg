package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const token = "ghu_secret"

// fake est un faux GitHub : [answers] donne la réponse de chaque demande
// (« GET /user »), et [requests] garde les demandes reçues, avec leur contenu.
type fake struct {
	answers  map[string]answer
	requests []string
}

type answer struct {
	status int
	body   any
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	key := r.Method + " " + r.URL.RequestURI()
	f.requests = append(f.requests, fmt.Sprintf("%s %v", key, body))
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(r.URL.Path, "/login/") != (auth == "") || auth != "" && auth != "Bearer "+token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	a, ok := f.answers[key]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if location, ok := a.body.(string); ok && a.status == http.StatusMovedPermanently {
		w.Header().Set("Location", location)
	}
	w.WriteHeader(a.status)
	_ = json.NewEncoder(w).Encode(a.body)
}

type object = map[string]any

func newFake(t *testing.T, answers map[string]answer) (*fake, *Client) {
	f := &fake{answers: answers}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	c := New()
	c.Web, c.API = server.URL, server.URL
	return f, c
}

func repo(owner, name string, change object) object {
	r := object{"name": name, "owner": object{"login": owner}, "private": true, "archived": false,
		"default_branch": "main", "permissions": object{"admin": true}}
	for k, v := range change {
		r[k] = v
	}
	return r
}

func TestCodeStates(t *testing.T) {
	f, c := newFake(t, map[string]answer{"POST /login/device/code": {200, object{
		"device_code": "secret", "user_code": "WDJB-MJHT", "verification_uri": "https://github.com/login/device", "interval": 7}}})
	ctx := context.Background()
	code, err := c.RequestCode(ctx)
	if err != nil || code.User != "WDJB-MJHT" || code.Page != "https://github.com/login/device" || code.Interval.Seconds() != 7 {
		t.Fatalf("%+v, %v", code.User, err)
	}
	if s := fmt.Sprint(code); strings.Contains(s, "secret") {
		t.Errorf("code secret montré : %s", s)
	}
	for body, want := range map[string]State{"authorization_pending": Pending, "slow_down": SlowDown, "expired_token": Expired, "access_denied": Refused} {
		f.answers["POST /login/oauth/access_token"] = answer{200, object{"error": body}}
		if a, err := c.CheckCode(ctx, code); err != nil || a.State != want {
			t.Errorf("%s : %v, %v", body, a.State, err)
		}
	}
	f.answers["POST /login/oauth/access_token"] = answer{200, object{"access_token": token}}
	a, err := c.CheckCode(ctx, code)
	if err != nil || a.State != Accepted || a.Account == nil {
		t.Fatalf("%v, %v", a.State, err)
	}
	if last := f.requests[len(f.requests)-1]; !strings.Contains(last, "device_code:secret") || !strings.Contains(last, ClientID) {
		t.Errorf("demande %s", last)
	}
	f.answers["POST /login/oauth/access_token"] = answer{200, object{"error": "device_flow_disabled"}}
	if _, err := c.CheckCode(ctx, code); err == nil {
		t.Error("erreur inconnue acceptée")
	}
}

func TestSpacesOfEveryPageAndInstallation(t *testing.T) {
	first := make([]object, perPage)
	for i := range first {
		first[i] = repo("camille", fmt.Sprintf("projet-%03d", i), nil)
	}
	_, c := newFake(t, map[string]answer{
		"GET /user": {200, object{"login": "camille"}},
		"GET /user/installations?per_page=100&page=1": {200, object{"installations": []object{
			{"id": 1, "suspended_at": nil, "account": object{"login": "Camille"}},
			{"id": 2, "suspended_at": nil, "account": object{"login": "equipe"}},
			{"id": 3, "suspended_at": "2026-01-01", "account": object{"login": "autre"}}}}},
		"GET /user/installations/1/repositories?per_page=100&page=1": {200, object{"repositories": first}},
		"GET /user/installations/1/repositories?per_page=100&page=2": {200, object{"repositories": []object{
			repo("camille", "notium-notes", nil), repo("camille", "blog", object{"private": false}),
			repo("autre", "invitee", object{"permissions": object{"admin": false}})}}},
		"GET /user/installations/2/repositories?per_page=100&page=1": {200, object{"repositories": []object{
			repo("equipe", "notium-notes", object{"archived": true})}}},
	})
	a := &account{client: c, token: token}
	list, installed, err := a.Spaces(context.Background())
	if err != nil || !installed || len(list) != perPage+3 {
		t.Fatalf("%d espaces, %v, %v", len(list), installed, err)
	}
	if s := MadeByNotium(list, "camille"); s != &list[0] || s.Address() != "git@github.com:camille/notium-notes.git" {
		t.Errorf("premier espace %+v", list[0])
	}
	if list[1].Name != "blog" || list[1].Private {
		t.Errorf("deuxième espace %+v", list[1])
	}
	if i := slices.IndexFunc(list, func(s Space) bool { return s.Owner == "equipe" }); i < 1 || !list[i].Archived {
		t.Errorf("espace de l'organisation : %d", i)
	}
}

// Notium installé seulement chez une organisation, ou suspendu, n'est pas
// autorisé sur le compte.
func TestSpacesWithoutInstallation(t *testing.T) {
	for _, list := range [][]object{nil,
		{{"id": 2, "account": object{"login": "equipe"}}},
		{{"id": 1, "suspended_at": "2026-01-01", "account": object{"login": "camille"}}}} {
		_, c := newFake(t, map[string]answer{
			"GET /user": {200, object{"login": "camille"}},
			"GET /user/installations?per_page=100&page=1": {200, object{"installations": list}},
		})
		a := &account{client: c, token: token}
		if spaces, installed, err := a.Spaces(context.Background()); err != nil || installed || len(spaces) > 0 {
			t.Errorf("%v : %v, %v, %v", list, spaces, installed, err)
		}
	}
}

func TestRecognizedSpaces(t *testing.T) {
	files := func(paths ...string) answer {
		var tree []object
		for _, p := range paths {
			tree = append(tree, object{"type": "blob", "path": p})
		}
		return answer{200, object{"tree": append(tree, object{"type": "tree", "path": "dossier"})}}
	}
	for name, c := range map[string]struct {
		contents answer
		tree     answer
		want     bool
	}{
		"vide":           {contents: answer{404, object{}}, want: true},
		"note":           {answer{200, []object{}}, files("README.md", "Perso/20261219_090000_000001.md"), true},
		"dossier Notium": {answer{200, []object{}}, files("a.txt", ".notium_voice/2026/12/19/a.ogg"), true},
		"cachés":         {answer{200, []object{}}, files(".gitignore", ".config/a"), true},
		"code":           {answer{200, []object{}}, files("main.go", ".gitignore"), false},
	} {
		_, client := newFake(t, map[string]answer{
			"GET /repos/camille/notes/contents/":                      c.contents,
			"GET /repos/camille/notes/git/trees/main%2Fa?recursive=1": c.tree,
		})
		a := &account{client: client, token: token}
		if got, err := a.Recognized(context.Background(), Space{Owner: "camille", Name: "notes", branch: "main/a"}); err != nil || got != c.want {
			t.Errorf("%s : %v, %v", name, got, err)
		}
	}
}

func TestAddKey(t *testing.T) {
	s := Space{Owner: "camille", Name: "notes"}
	for name, c := range map[string]struct {
		keys []object
		post answer
		want KeyResult
		sent bool
	}{
		"ajoutée":       {nil, answer{201, object{}}, KeyAdded, true},
		"déjà là":       {[]object{{"key": "ssh-ed25519 AAAA", "read_only": false}}, answer{}, KeyPresent, false},
		"lecture seule": {[]object{{"key": "ssh-ed25519 AAAA", "read_only": true}}, answer{422, object{"errors": []object{{"message": "key is already in use"}}}}, KeyUsedElsewhere, true},
		"sur un autre":  {nil, answer{422, object{"errors": []object{{"message": "key is already in use"}}}}, KeyUsedElsewhere, true},
	} {
		if c.keys == nil {
			c.keys = []object{}
		}
		f, client := newFake(t, map[string]answer{
			"GET /repos/camille/notes/keys?per_page=100": {200, c.keys}, "POST /repos/camille/notes/keys": c.post})
		a := &account{client: client, token: token}
		got, err := a.AddKey(context.Background(), s, "Notium BG, pc-camille", "ssh-ed25519 AAAA cle\n")
		if err != nil || got != c.want || len(f.requests) == 2 != c.sent {
			t.Errorf("%s : %v, %v, %q", name, got, err, f.requests)
		}
		if c.sent && !strings.HasSuffix(f.requests[1], "map[key:ssh-ed25519 AAAA read_only:false title:Notium BG, pc-camille]") {
			t.Errorf("%s : %s", name, f.requests[1])
		}
	}
}

// CA-BG-15 : l'accès au compte n'apparaît dans aucun message, ne suit pas une
// redirection, et ne sert plus une fois oublié.
func TestCABG15AccessStaysPrivate(t *testing.T) {
	other := 0
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { other++ }))
	defer elsewhere.Close()
	f, c := newFake(t, map[string]answer{"GET /user": {301, elsewhere.URL}})
	a := &account{client: c, token: token}
	ctx := context.Background()
	_, err := a.Login(ctx)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Status != 301 || other > 0 {
		t.Errorf("redirection : %v, %d demandes ailleurs", err, other)
	}
	for _, s := range []string{err.Error(), fmt.Sprint(a), fmt.Sprintf("%+v %#v", a, a)} {
		if strings.Contains(s, token) {
			t.Errorf("accès montré : %s", s)
		}
	}
	a.Forget()
	n := len(f.requests)
	if _, err := a.Login(ctx); err == nil || len(f.requests) != n || a.token != "" {
		t.Errorf("accès encore utilisé : %v", err)
	}
	c.API = "http://127.0.0.1:1"
	if _, err := (&account{client: c, token: token}).Login(ctx); err == nil || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("sans réseau : %v", err)
	}
}

func TestKeysPage(t *testing.T) {
	if got := KeysPage("git@github.com:camille/notium-notes.git"); got != "https://github.com/camille/notium-notes/settings/keys" {
		t.Error(got)
	}
	if got := KeysPage("git@gitlab.com:camille/notes.git"); got != "" {
		t.Error(got)
	}
}
