package updates

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var day = time.Date(2027, 1, 4, 9, 0, 0, 0, time.Local)

func version(t *testing.T, text string) Version {
	t.Helper()
	v, ok := Parse(text)
	if !ok {
		t.Fatalf("%q refusé", text)
	}
	return v
}

func TestTheAddressNeverChanges(t *testing.T) {
	if URL != "https://notium.org/latest/notium-bg.txt" {
		t.Error(URL)
	}
}

// CA-BG-10 : comparaison nombre par nombre.
func TestCABG10NewerThan(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.10.0", "1.9.0", true}, {"2.0.0", "1.10.5", true}, {"1.1.10", "1.1.9", true},
		{"1.1.0", "1.1.0", false}, {"1.0.9", "1.1.0", false},
	} {
		if got := version(t, c.a).NewerThan(version(t, c.b)); got != c.want {
			t.Errorf("%s plus récente que %s : %v", c.a, c.b, got)
		}
	}
}

// CA-BG-10 : toute réponse autre qu'un numéro de version est un échec.
func TestCABG10OnlyAVersionNumberIsAccepted(t *testing.T) {
	status, body := 200, ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	for _, good := range []string{"1.2.0", "1.2.0\n", "1.2.0\r\n", "1.2.0\nautre chose\n"} {
		body = good
		if v, err := Latest(context.Background(), server.URL); err != nil || v != (Version{1, 2, 0}) {
			t.Errorf("%q : %v, %v", good, v, err)
		}
	}
	for _, bad := range []string{"", "\n1.2.0", "<html>Wi-Fi</html>", "1.2.0 disponible", "1.2", "v1.2.0", "1.2.0-essai.4", "\xff\xfe1", "1.2.0\n" + strings.Repeat("x", 1100)} {
		body = bad
		if v, err := Latest(context.Background(), server.URL); err == nil {
			t.Errorf("%.20q accepté : %v", bad, v)
		}
	}
	status, body = 404, "1.2.0"
	if _, err := Latest(context.Background(), server.URL); err == nil {
		t.Error("page introuvable acceptée")
	}
	server.Close()
	if _, err := Latest(context.Background(), server.URL); err == nil {
		t.Error("panne acceptée")
	}
}

func TestCABG10NoRedirectOutsideHTTPS(t *testing.T) {
	followed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ailleurs" {
			followed = true
			_, _ = w.Write([]byte("1.2.0"))
			return
		}
		http.Redirect(w, r, "/ailleurs", http.StatusFound)
	}))
	defer server.Close()
	if _, err := Latest(context.Background(), server.URL); err == nil || followed {
		t.Errorf("redirection suivie : %v, %v", followed, err)
	}
}

func TestCABG10ASilentServerIsGivenUp(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := Latest(ctx, server.URL); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("erreur %v", err)
	}
}

// La requête ne dit rien du poste ni de la version installée.
func TestCABG10TheRequestTellsNothing(t *testing.T) {
	var header http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header
		_, _ = w.Write([]byte("1.2.0"))
	}))
	defer server.Close()
	if _, err := Latest(context.Background(), server.URL); err != nil {
		t.Fatal(err)
	}
	if len(header) != 2 || header.Get("User-Agent") != "Notium BG" || header.Get("Accept-Encoding") != "gzip" {
		t.Errorf("en-têtes %v", header)
	}
}

// CA-BG-10 : une tentative par jour, même après un échec.
func TestCABG10OneAttemptADay(t *testing.T) {
	if !(State{}).Due(day) {
		t.Error("première vérification")
	}
	for _, err := range []error{nil, errors.New("panne")} {
		s := State{}.After(day, Version{1, 2, 0}, err)
		if s.Due(day.Add(Interval - time.Minute)) {
			t.Errorf("trop tôt après %v", err)
		}
		if !s.Due(day.Add(Interval)) || !s.Due(day.Add(-time.Hour)) {
			t.Errorf("attendue après %v", err)
		}
	}
}

// CA-BG-10 : l'échec est signalé au septième jour différent.
func TestCABG10FailureAfterSevenDays(t *testing.T) {
	installed, failure := Version{1, 1, 0}, errors.New("panne")
	s := State{}
	for i := range FailedDays {
		if _, _, failing := s.Notice(installed); failing {
			t.Fatalf("signalé après %d jours", i)
		}
		at := day.AddDate(0, 0, 3*i) // Les jours sans essai ne comptent pas.
		s = s.After(at, Version{}, failure).After(at.Add(time.Hour), Version{}, failure)
	}
	if _, _, failing := s.Notice(installed); !failing {
		t.Error("pas signalé après 7 jours")
	}
	s = s.After(day, installed, nil)
	if _, available, failing := s.Notice(installed); available || failing || len(s.Failed) != 0 {
		t.Errorf("après une réussite : %+v", s)
	}
}

// Une version déjà connue l'emporte sur l'échec, et disparaît une fois
// installée.
func TestCABG10KnownVersionWins(t *testing.T) {
	s := State{Latest: "1.2.0", Failed: make([]string, FailedDays)}
	if v, available, failing := s.Notice(Version{1, 1, 0}); !available || failing || v.String() != "1.2.0" {
		t.Errorf("%v %v %v", v, available, failing)
	}
	if _, available, _ := s.Notice(Version{1, 2, 0}); available {
		t.Error("annoncée une fois installée")
	}
}

func TestStateIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "versions.json")
	if s := Read(path); !s.Attempt.IsZero() {
		t.Errorf("absent : %+v", s)
	}
	if err := Write(path, State{}.After(day, Version{1, 2, 0}, nil)); err != nil {
		t.Fatal(err)
	}
	if s := Read(path); !s.Attempt.Equal(day) || s.Latest != "1.2.0" {
		t.Errorf("relu : %+v", s)
	}
	if err := os.WriteFile(path, []byte("{abîmé"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := Read(path); !s.Attempt.IsZero() {
		t.Errorf("abîmé : %+v", s)
	}
	for range 2 { // Déjà supprimé : pas une erreur.
		if err := Forget(path); err != nil {
			t.Error(err)
		}
	}
}
