package web

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/z354prance/undermynd/internal/job"
	"github.com/z354prance/undermynd/internal/pipeline"

	"github.com/z354prance/undermynd/internal/arr"
	"github.com/z354prance/undermynd/internal/mediaserver"
)

func TestSourceOf(t *testing.T) {
	cases := []struct {
		name, arrSrc string
		remux        bool
		want         string
	}{
		{"Chicago.Fire.S08E16.1080p.AMZN.WEB-DL.DDP5.1.H.264-KiNGS.mkv", "", false, "source"},
		{"Movie.2010.1080p.BluRay.x264-SPARKS.mkv", "", false, "encode"},
		{"Movie.2010.720p.BRRip.XviD.avi", "", false, "encode"},
		{"Show.S01E01.720p.HDTV.x264-KILLERS.mkv", "", false, "encode"},
		{"Show.S02E03.1080p.WEBRip.x264-ION10.mp4", "", false, "encode"},
		{"Show.S02E03.1080p.WEB.H264-GGEZ.mkv", "", false, "source"},
		{"Movie.2001.1080p.BluRay.REMUX.AVC.DTS-HD.MA-FGT.mkv", "", false, "source"},
		{"Movie (2004).mkv", "webrip", false, "encode"},
		{"Movie (2004).mkv", "bluray", true, "source"},
		{"Movie (2004).mkv", "bluray", false, "encode"},
		{"Movie (2004).mkv", "", false, ""},
		{"Netflix Docs S01E01.mkv", "", false, ""}, // "nf" only as its own word
	}
	for _, c := range cases {
		if got, _ := sourceOf(c.name, c.arrSrc, c.remux); got != c.want {
			t.Errorf("%s (%s): %q, want %q", c.name, c.arrSrc, got, c.want)
		}
	}
}

func TestClassify(t *testing.T) {
	ix := &idIndex{
		movies: map[string]arr.Entry{"dune (2021)": {TMDB: 438631, Title: "Dune", Year: 2021, Source: "webrip"}},
		series: map[string]arr.Entry{"suits": {TVDB: 247808, Title: "Suits"}, "frieren": {TVDB: 1, Anime: true}},
		server: map[string]mediaserver.Movie{"heat (1995)/heat.mkv": {TMDB: 949, Title: "Heat", Year: 1995}},
	}
	cases := []struct{ path, way, kind string }{
		{"/media/Movies/Dune (2021)/Dune.mkv", "redownload", "movie"},
		{"/media/TV/Suits/Season 1/Suits.S01E01.720p.HDTV.x264-ASAP.mkv", "redownload", "show"},
		{"/media/TV/Suits/Season 2/Suits.S02E01.1080p.WEB-DL.H264.mkv", "reencode", "show"},
		{"/media/TV/Frieren/Frieren - 01.mkv", "reencode", ""},
		{"/media/Anime/Show/Show - 01 [x264].mkv", "reencode", ""},
		{"/media/Movies/Heat (1995)/Heat.mkv", "reencode", "movie"}, // not known: no tags, not in Radarr
		{"/media/Movies/Unknown (1990)/x264 file.mkv", "reencode", ""},
	}
	for _, c := range cases {
		f := potFile{Path: c.path}
		ix.classify(&f)
		if f.Way != c.way || f.Kind != c.kind {
			t.Errorf("%s: %s %s (%s), want %s %s", c.path, f.Way, f.Kind, f.Why, c.way, c.kind)
		}
	}
}

// Re-encode files are grouped by their movie or show folder, not by season.
func TestPotentialGroups(t *testing.T) {
	cases := map[string]string{
		"The Good Wife/Season 2/a.mkv":     "The Good Wife",
		"TV/Suits/Season 01/b.mkv":         "TV/Suits",
		"Doctor Who (2005)/Specials/c.mkv": "Doctor Who (2005)",
		"Show/S02/Extras/d.mkv":            "Show",
		"Movies/Heat (1995)/Heat.mkv":      "Movies/Heat (1995)",
		"Heat (1995)/Heat.mkv":             "Heat (1995)",
		"Season 1/e.mkv":                   "Season 1",
		"loose.mkv":                        "loose.mkv",
		"Steins Gate/Steins Gate - 01.mkv": "Steins Gate",
	}
	for rel, want := range cases {
		if got := splitRel(rel); got != want {
			t.Errorf("%s: %q, want %q", rel, got, want)
		}
	}
}

// Files Tdarr converted since the scan leave the re-encode list at once.
func TestPotentialDropsConverted(t *testing.T) {
	srv, _ := backupServer(t, 3)
	at := time.Now().Add(-time.Hour)
	a, b := "/media/TV/Suits/a.mkv", "/media/TV/Suits/b.mkv"
	srv.pot.loaded = true
	srv.pot.sum = &potSummary{At: at, Older: potGroup{Files: 2, Bytes: 30}, Reencode: potGroup{Files: 2, Bytes: 30},
		Groups: []potReGroup{{Key: "TV/Suits", Name: "Suits", Files: 2, Bytes: 30, Paths: []string{a, b}, Sizes: []int64{10, 20}}}}
	if err := srv.Store.Put(job.Job{ID: pipeline.ReencodeID(a), Name: "a", State: job.Cleaned, StateChanged: time.Now(), Created: time.Now(), Updated: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if j, ok := srv.Store.Get(pipeline.ReencodeID(a)); !ok || j.State != job.Cleaned {
		t.Fatalf("stored %+v %v", j, ok)
	}
	rec := httptest.NewRecorder()
	srv.adminPotential(rec, httptest.NewRequest("GET", "/", nil))
	var out struct {
		Summary   potSummary          `json:"summary"`
		Converted struct{ Files int } `json:"converted"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	g := out.Summary.Groups
	if len(g) != 1 || g[0].Files != 1 || g[0].Bytes != 20 || out.Summary.Reencode.Bytes != 20 || out.Converted.Files != 1 || g[0].Paths != nil {
		t.Fatalf("%s", rec.Body.String())
	}
}
