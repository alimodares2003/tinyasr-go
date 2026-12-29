package main

import (
	"embed"
	"flag"
	"html/template"
	"log"
	"net/http"
	"time"

	"github.com/alimodares2003/tinyasr-go/asr"
)

//go:embed web
var assets embed.FS

type server struct{ engine *asr.Engine }

func (s server) routes() http.Handler {
	view := template.Must(template.ParseFS(assets, "web/index.html"))
	data := struct {
		Default   string
		Languages []string
	}{s.engine.DefaultLanguage(), s.engine.Languages()}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", s.websocket)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := view.Execute(w, data); err != nil {
			log.Print(err)
		}
	})
	for _, file := range []string{"app.js", "mic.js", "style.css"} {
		mux.HandleFunc("GET /"+file, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, assets, "web/"+file)
		})
	}
	return mux
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	assetsDir := flag.String("assets", ".tinyasr", "directory installed by setup.sh")
	path := flag.String("model", "", "restrict recognition to a single .tzf.gz file")
	lang := flag.String("lang", "en", "default spoken language")
	beam := flag.Int("beam", asr.DefaultBeamWidth, "correction search width (1–8)")
	flag.Parse()

	engine, err := asr.Open(asr.Config{AssetsDir: *assetsDir, ModelPath: *path, DefaultLanguage: *lang, BeamWidth: *beam})
	if err != nil {
		return err
	}
	defer engine.Close()

	// Pay the default model's cold start cost before accepting microphone audio.
	warm, err := engine.NewSession("")
	if err != nil {
		return err
	}
	warm.Close()

	app := server{engine: engine}
	httpServer := http.Server{Addr: *addr, Handler: app.routes(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("TinyASR (%s) at http://%s", engine.DefaultLanguage(), *addr)
	return httpServer.ListenAndServe()
}
