package main

import (
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
)

type application struct {
	upstreamConfig struct {
		hostname    string
		bucket_name string
		https       bool
	}
	localConfig struct {
		localPath  string
		listenPort string
	}
}

func (app *application) isFileUpstream(filePath string) (*http.Response, bool) {
	url := ""
	if app.upstreamConfig.https {
		url += "https://"
	} else {
		url += "http://"
	}
	url += app.upstreamConfig.hostname
	if strings.Split(filePath, "/")[0] != app.upstreamConfig.bucket_name {
		url += "/" + app.upstreamConfig.bucket_name
	}
	url += "/" + filePath
	resp, err := http.Get(url)
	if err != nil {
		log.Infof("Error accessing %s: %v", filePath, err)
		return nil, false
	}
	log.Infof("Found upstream at %s", url)
	return resp, true
}

func (app *application) handler(w http.ResponseWriter, r *http.Request) {
	splitPath := strings.Split(r.URL.Path[1:], "/")
	var pathToCheck string
	var normalizedPath string
	if splitPath[0] == "system" || splitPath[0] == app.upstreamConfig.bucket_name {
		log.Infof("Requested path has a prefix we need to normalize")
		normalizedPath = strings.Join(splitPath[1:], "/")
		pathToCheck = path.Join(app.localConfig.localPath, normalizedPath)
		log.Infof("Normalized path: %s", pathToCheck)
	} else {
		pathToCheck = path.Join(app.localConfig.localPath, r.URL.Path[1:])
		normalizedPath = r.URL.Path[1:]
	}

	if _, err := os.Stat(pathToCheck); err == nil {
		log.Infof("File exists at %s", pathToCheck)
		w.Header().Add("X-DatBoi-Cache-Hit", "true")
		http.ServeFile(w, r, pathToCheck)
		return
	} else {
		log.Infof("File %s does not exist locally\n", pathToCheck)
		log.Infof("Checking upstream...")
		resp, isUpstream := app.isFileUpstream(normalizedPath)
		defer resp.Body.Close()
		if isUpstream {
			log.Infof("Found upstream, forwarding...")
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				log.Warnf("Error parsing response body from upstream: %v", err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			for key, value := range resp.Header {
				for _, listVal := range value {
					w.Header().Add(key, listVal)
				}
			}

			w.Header().Add("X-DatBoi-Cache-Hit", "false")
			w.Write(body)
			return
		}
	}
	log.Infof("File was not found on the filesystem or upstream.")
	http.NotFound(w, r)
}

func main() {
	app := new(application)

	app.upstreamConfig.hostname = os.Getenv("UPSTREAM_HOSTNAME")
	app.upstreamConfig.bucket_name = os.Getenv("UPSTREAM_BUCKET_NAME")

	app.localConfig.localPath = os.Getenv("LOCAL_MEDIA_PATH")

	if os.Getenv("UPSTREAM_HTTPS") == "" {
		app.upstreamConfig.https = true
	} else {
		val, err := strconv.ParseBool(os.Getenv("UPSTREAM_HTTPS"))
		if err != nil {
			log.Fatalf("Error parsing `UPSTREAM_HTTPS`: %v", err)
		}
		app.upstreamConfig.https = val
	}

	if os.Getenv("LISTEN_PORT") == "" {
		app.localConfig.listenPort = ":8080"
	} else {
		val := os.Getenv("UPSTREAM_HTTPS")

		app.localConfig.listenPort = ":" + val
	}

	if app.upstreamConfig.hostname == "" {
		log.Fatal("hostname for the upstream must be provided")
	}

	if app.upstreamConfig.bucket_name == "" {
		log.Fatal("bucket name for the upstream must be provided")
	}

	if app.localConfig.localPath == "" {
		log.Fatal("a local path to the media must be provided")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", app.handler)

	srv := &http.Server{
		Addr:         "0.0.0.0" + app.localConfig.listenPort,
		Handler:      mux,
		IdleTimeout:  time.Minute,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	log.Printf("starting server on %s", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server failed: %v", err)
	}
}
