package serve

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"

	"github.com/oschina/mothx/internal/config"
	providerfactory "github.com/oschina/mothx/internal/provider/factory"
	"github.com/oschina/mothx/internal/serve/openaiapi"
)

func (rt *channelRuntime) handleProviderOAuth(srv *openaiapi.Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if media != "application/json" {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		var in providerfactory.OAuthRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&in) != nil || decoder.Decode(new(any)) != io.EOF {
			writeJSON(w, 400, map[string]string{"error": "invalid OAuth request"})
			return
		}
		rt.settingsMu.Lock()
		defer rt.settingsMu.Unlock()
		view, err := rt.providerOAuth.Handle(in, func(settings *config.Settings) error {
			if srv != nil {
				if err := srv.ApplySettings(settings); err != nil {
					return err
				}
			}
			if rt.dispatcher != nil {
				if err := rt.dispatcher.ApplySettings(settings); err != nil {
					return err
				}
			}
			rt.refreshKnowledgeServiceSettings(settings)
			return nil
		})
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, view)
	}
}
