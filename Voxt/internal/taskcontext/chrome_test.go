package taskcontext

import (
	"context"
	"encoding/json"
	"github.com/coder/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChromeSite(t *testing.T) {
	if Site("https://github.com/a/b/pull/3?q=x") != "github.com" {
		t.Fatal("regular page")
	}
	for _, raw := range []string{"file:///tmp/a", "http://x.com", "https://x.com:8888", "https://a@x.com/", "https://x.com/%6cogin", "https://x.com/a?access_token=secret", "https://127.0.0.1", "chrome://settings", "https://a.local/"} {
		if Site(raw) != "" {
			t.Fatal(raw)
		}
	}
	for _, d := range []string{"0\n/devtools/browser", "123\n//remote", "123\n/devtools/browser/x?y", "65536\n/devtools/browser", "123\n/devtools/browser/../x"} {
		if endpoint(d) != "" {
			t.Fatal(d)
		}
	}
	if endpoint("1234\n/devtools/browser/a-b") != "ws://127.0.0.1:1234/devtools/browser/a-b" {
		t.Fatal("port")
	}
}
func TestChromeRead(t *testing.T) {
	const raw = "https://github.com/a/b/pull/42"
	for _, mode := range []string{"normal", "duplicate", "redirect", "reloaded", "hidden"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				c, err := websocket.Accept(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer c.CloseNow()
				for {
					_, b, e := c.Read(ctx)
					if e != nil {
						return
					}
					var q struct {
						ID                int
						Method, SessionID string
						Params            params
					}
					if json.Unmarshal(b, &q) != nil {
						t.Error("request")
						return
					}
					out := params{}
					switch q.Method {
					case "Target.getTargets":
						target := params{"type": "page", "url": raw, "targetId": "t"}
						tabs := []params{target, {"type": "page", "url": "https://other.org/", "targetId": "other"}}
						if mode == "duplicate" {
							tabs = append(tabs, target)
						}
						out["targetInfos"] = tabs
					case "Target.attachToTarget":
						if mode == "duplicate" || q.Params["targetId"] != "t" {
							t.Error("wrong tab")
						}
						out["sessionId"] = "s"
					case "Page.getFrameTree":
						f := params{"id": "f", "loaderId": "l", "url": raw}
						if mode == "redirect" {
							f["url"] = "https://other.org/"
						}
						if mode == "reloaded" && q.ID > 3 {
							f["loaderId"] = "new"
						}
						out["frameTree"] = params{"frame": f}
					case "Page.createIsolatedWorld":
						out["executionContextId"] = 12
					case "Runtime.evaluate":
						if mode == "redirect" || q.SessionID != "s" || q.Params["contextId"] != float64(12) || !strings.Contains(q.Params["expression"].(string), raw) {
							t.Error("unapproved evaluation")
						}
						v := "hello"
						if mode == "hidden" {
							v = ""
						}
						out["result"] = params{"value": v}
					default:
						t.Error(q.Method)
						return
					}
					data, _ := json.Marshal(params{"id": q.ID, "sessionId": q.SessionID, "result": out})
					if c.Write(ctx, websocket.MessageText, data) != nil {
						return
					}
				}
			}))
			defer srv.Close()
			v, err := read(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), raw)
			if mode == "normal" {
				if err != nil || v != "hello" {
					t.Fatal(v, err)
				}
			} else if err == nil || v != "" {
				t.Fatal(mode, v, err)
			}
		})
	}
}
