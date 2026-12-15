package gui

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/yetone/magpie/internal/apprun"
)

// A manual restart keeps the current binary. Web.Wait restarts the web UI
// in place, while the desktop bundle reopens the app.
func restartSelfNow(web, window bool, view string) bool {
	if web {
		webReexec.Store(true)
		return true
	}
	bundle := apprun.Bundle()
	exe := ""
	if bundle == "" {
		var err error
		if exe, err = apprun.Executable(); err != nil {
			log.Println("restart:", err)
			return false
		}
	}
	// On macOS this action also reopens the window.
	if bundle != "" {
		window = true
	}
	var err error
	if bundle != "" {
		err = apprun.Relaunch(bundle, window, false)
	} else {
		err = apprun.RelaunchBinary(exe, window, view)
	}
	if err != nil {
		// nothing would open it again: it runs on, and the page says so
		log.Println("restart:", err)
		return false
	}
	return true
}

// restartAppFrom is restartSelfNow for a page: the app's, a browser's on
// the app's page (the app restarts, its window back if it was up), or
// magpie web's (it runs again in its place). view is the tab the window's
// page is on, to come back to it.
func restartAppFrom(w Windows, view string) (Windows, bool) {
	if a, ok := w.(appWebHost); ok {
		return a.app, restartSelfNow(false, mainShown(a.app), "")
	}
	return w, restartSelfNow(ownWeb(w), view != "" || mainShown(w), view)
}

func restartRoutes(mux *http.ServeMux, w Windows) {
	mux.HandleFunc("POST /api/restart", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			View string `json:"view"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in) // nothing sent: no tab to come back to
		app, ok := restartAppFrom(w, in.View)
		if !ok {
			fail(rw, errors.New("magpie couldn't start again: quit it and open it again"))
			return
		}
		rw.WriteHeader(http.StatusNoContent)
		go app.Quit()
	})
}

// mainShown says whether the app's window is up, for a restart asked for
// from the panel to bring it back.
func mainShown(w Windows) bool {
	s, ok := w.(interface{ MainShown() bool })
	return ok && s.MainShown()
}
