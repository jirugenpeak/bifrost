package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/jirugenpeak/bifrost/internal/handoff"
	"github.com/jirugenpeak/bifrost/internal/platform"
)

type arrangement struct {
	Display string           `json:"display"`
	Side    handoff.Side     `json:"side"`
	Local   handoff.EdgeSpan `json:"local"`
	Remote  handoff.EdgeSpan `json:"remote"`
}

func wholeArrangement(display string, side handoff.Side) arrangement {
	whole := handoff.EdgeSpan{End: handoff.FullEdge}
	return arrangement{Display: display, Side: side, Local: whole, Remote: whole}
}

func (a arrangement) valid() bool {
	switch a.Side {
	case handoff.Left, handoff.Right, handoff.Above, handoff.Below:
		return a.Display != "" && a.Local.Valid() && a.Remote.Valid()
	default:
		return false
	}
}

func readArrangement(path string) (arrangement, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return arrangement{}, err
	}
	var layout arrangement
	if json.Unmarshal(data, &layout) != nil || !layout.valid() {
		return arrangement{}, errors.New("invalid saved display arrangement")
	}
	return layout, nil
}

func writeArrangement(path string, layout arrangement) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".layout-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(layout)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

type arrangementKey struct{}
type arrangementReporterKey struct{}

type arrangementSession struct {
	Path   string
	Layout arrangement
	Remote handoff.Display
}

//go:embed arranger/index.html
var arrangerPage []byte

//go:embed arranger/arrange.js
var arrangerScript []byte

func openArranger(ctx context.Context, session arrangementSession) error {
	monitors, err := platform.Monitors()
	if err != nil {
		return err
	}
	var token [24]byte
	if _, err := rand.Read(token[:]); err != nil {
		return err
	}
	root := "/" + hex.EncodeToString(token[:]) + "/"
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()

	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	app := &http.Server{
		Handler:           arrangementHandler(root, session, monitors),
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
	}
	stop := context.AfterFunc(ctx, func() { app.Close() })
	defer stop()
	exited := make(chan error, 1)
	go func() { exited <- app.Serve(listener) }()
	if err := exec.CommandContext(ctx, "open", "http://"+listener.Addr().String()+root).Run(); err != nil {
		app.Close()
		return err
	}
	err = <-exited
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func arrangementHandler(root string, session arrangementSession, monitors []platform.Monitor) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+root+"{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(arrangerPage)
	})
	mux.HandleFunc("GET "+root+"arrange.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write(arrangerScript)
	})
	mux.HandleFunc("GET "+root+"layout", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			Layout arrangement        `json:"layout"`
			Mac    []platform.Monitor `json:"mac"`
			Remote handoff.Display    `json:"remote"`
		}{session.Layout, monitors, session.Remote})
	})
	mux.HandleFunc("POST "+root+"layout", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "Expected JSON", http.StatusUnsupportedMediaType)
			return
		}
		var layout arrangement
		reader := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		reader.DisallowUnknownFields()
		if reader.Decode(&layout) != nil || reader.Decode(new(any)) != io.EOF || !layout.valid() {
			http.Error(w, "Choose a display and an overlapping edge.", http.StatusBadRequest)
			return
		}
		for _, monitor := range monitors {
			if monitor.ID == layout.Display {
				if err := writeArrangement(session.Path, layout); err != nil {
					fmt.Fprintln(os.Stderr, "Bifrost arranger:", err)
					http.Error(w, "Could not save the arrangement.", http.StatusInternalServerError)
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		http.Error(w, "The Mac display is unavailable.", http.StatusBadRequest)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}
