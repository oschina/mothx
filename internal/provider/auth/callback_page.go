package auth

import (
	"embed"
	"html/template"
	"io"
	"sync"
)

type callbackPageData struct {
	Success bool
	TitleZH string
	TitleEN string
	BodyZH  string
	BodyEN  string
	Message string
	Status  string
}

// Inline the original logos so the callback needs no image requests.
// MothX: docs/assets/mothx.svg
// Moark: https://ai-assets.moark.com/_next/static/media/logo-moark-full.0hjbtk6109jjl.svg
//
//go:embed callback/page.html callback/*.svg
var callbackAssets embed.FS

var callbackPageTemplate = template.Must(template.ParseFS(callbackAssets, "callback/page.html", "callback/*.svg"))
var callbackPageMu sync.Mutex

func writeCallbackPage(w io.Writer, data callbackPageData) {
	callbackPageMu.Lock()
	defer callbackPageMu.Unlock()
	_ = callbackPageTemplate.Execute(w, data)
}
