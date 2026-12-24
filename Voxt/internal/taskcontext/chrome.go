// Package taskcontext reads one explicitly approved page, never an arbitrary
// browser command supplied by the model or by the page.
package taskcontext

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/coder/websocket"
)

var (
	ErrUnavailable = errors.New("Chrome connection unavailable")
	ErrChanged     = errors.New("Chrome page changed or ambiguous")
	ErrBlocked     = errors.New("page unsuitable for task context")
	hostName       = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,63}$`)
	privatePath    = regexp.MustCompile(`(?i)(^|[/_.-])(login|log-in|sign-?in|sign-?up|oauth2?|authorize|auth|password|reset|verify|checkout|payment|security|2fa|challenge|token)([/_.-]|$)`)
	pathID         = regexp.MustCompile(`^/devtools/browser(/[a-zA-Z0-9-]+)?$`)
)

// Site is the exact host shown to the user and used as the grant key.
// Never include a query, fragment, or credentials in the dialog or prompt.
func Site(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host != u.Hostname() || !hostName.MatchString(u.Host) || strings.Contains(raw, "\\") || privatePath.MatchString(u.Path) {
		return ""
	}
	for _, suffix := range []string{".local", ".localhost", ".internal", ".home", ".lan", ".corp"} {
		if strings.HasSuffix(u.Host, suffix) {
			return ""
		}
	}
	for k := range u.Query() {
		if privatePath.MatchString(k) || strings.EqualFold(k, "code") {
			return ""
		}
	}
	return u.Host
}

func endpoint(data string) string {
	parts := strings.Split(strings.TrimSpace(data), "\n")
	if len(parts) != 2 || !pathID.MatchString(parts[1]) {
		return ""
	}
	port, err := strconv.ParseUint(parts[0], 10, 16)
	if err != nil || port == 0 {
		return ""
	}
	return "ws://127.0.0.1:" + strconv.Itoa(int(port)) + parts[1]
}

// ReadChrome uses Chrome's opt-in local debugging endpoint. Never start
// Chrome with special flags, copy profile data, or follow a redirect.
func ReadChrome(ctx context.Context, raw string) (string, error) {
	if Site(raw) == "" {
		return "", ErrBlocked
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", ErrUnavailable
	}
	path := filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "DevToolsActivePort")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 512 {
		return "", ErrUnavailable
	}
	data, err := os.ReadFile(path)
	if err != nil || endpoint(string(data)) == "" {
		return "", ErrUnavailable
	}
	return read(ctx, endpoint(string(data)), raw)
}

type conn struct {
	socket  *websocket.Conn
	id      int
	session string
}
type params map[string]any

func (c *conn) call(ctx context.Context, method string, p params, out any) error {
	c.id++
	req := params{"id": c.id, "method": method, "params": p}
	if c.session != "" {
		req["sessionId"] = c.session
	}
	b, err := json.Marshal(req)
	if err != nil || c.socket.Write(ctx, websocket.MessageText, b) != nil {
		return ErrUnavailable
	}
	for {
		_, data, err := c.socket.Read(ctx)
		if err != nil {
			return ErrUnavailable
		}
		var r struct {
			ID        int
			SessionID string
			Result    json.RawMessage
			Error     json.RawMessage
		}
		if json.Unmarshal(data, &r) != nil {
			return ErrUnavailable
		}
		if r.ID == 0 {
			continue
		}
		if r.ID != c.id || r.SessionID != c.session || r.Error != nil || json.Unmarshal(r.Result, out) != nil {
			return ErrChanged
		}
		return nil
	}
}

func read(ctx context.Context, addr, raw string) (string, error) {
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ws, _, err := websocket.Dial(ctx, addr, &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		return "", ErrUnavailable
	}
	defer ws.CloseNow()
	ws.SetReadLimit(2 << 20)
	c := conn{socket: ws}
	var list struct {
		TargetInfos []struct{ Type, URL, TargetID, Subtype string }
	}
	if err := c.call(ctx, "Target.getTargets", params{"filter": []params{{"type": "page"}}}, &list); err != nil {
		return "", err
	}
	id := ""
	for _, tab := range list.TargetInfos {
		if tab.Type == "page" && tab.Subtype == "" && tab.URL == raw {
			if id != "" {
				return "", ErrChanged
			}
			id = tab.TargetID
		}
	}
	if id == "" {
		return "", ErrChanged
	}
	var attached struct{ SessionID string }
	if c.call(ctx, "Target.attachToTarget", params{"targetId": id, "flatten": true}, &attached) != nil || attached.SessionID == "" {
		return "", ErrChanged
	}
	c.session = attached.SessionID
	type frame struct{ ID, URL, URLFragment, LoaderID string }
	current := func() frame {
		var t struct{ FrameTree struct{ Frame frame } }
		if c.call(ctx, "Page.getFrameTree", params{}, &t) != nil {
			return frame{}
		}
		return t.FrameTree.Frame
	}
	f := current()
	if f.ID == "" || f.LoaderID == "" || f.URL+f.URLFragment != raw {
		return "", ErrChanged
	}
	var world struct{ ExecutionContextID int }
	if c.call(ctx, "Page.createIsolatedWorld", params{"frameId": f.ID}, &world) != nil || world.ExecutionContextID == 0 {
		return "", ErrChanged
	}
	var r struct {
		Result           struct{ Value string }
		ExceptionDetails json.RawMessage
	}
	expr := strings.Replace(extract, "APPROVED_URL", strconv.Quote(raw), 1)
	if c.call(ctx, "Runtime.evaluate", params{"contextId": world.ExecutionContextID, "expression": expr, "returnByValue": true, "silent": true, "timeout": 2000}, &r) != nil || r.ExceptionDetails != nil || current() != f {
		return "", ErrChanged
	}
	text := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) || unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, r.Result.Value))
	if text == "" || len([]rune(text)) > 12001 {
		return "", ErrBlocked
	}
	return text, nil
}

// The only script allowed runs in an isolated world on the main frame.
// Read rendered text nodes; skip form controls, editable text and frames.
const extract = `(()=>{
 if(location.href!==APPROVED_URL||document.visibilityState!=="visible"||
 document.querySelector('input[type=password],input[autocomplete="one-time-code"],input[autocomplete^="cc-"]'))return "";
 const root=document.querySelector('main,[role=main],article')||document.body;
 if(!root)return "";
 const walker=document.createTreeWalker(root,NodeFilter.SHOW_TEXT);
 const out=[];let size=0,n,visited=0;
 while((n=walker.nextNode())&&++visited<=40000){
 const e=n.parentElement;
 if(!e||e.isContentEditable||e.closest('form,button,select,textarea,script,style,noscript,template,iframe,[hidden],[aria-hidden=true],[role=textbox]'))continue;
 const t=n.nodeValue.trim();
 if(!t||!e.checkVisibility({opacityProperty:true,visibilityProperty:true}))continue;
 if(size+t.length+1>12000){out.push(t.slice(0,12000-size)+"…");break}
 out.push(t);size+=t.length+1;
 }
 return out.join("\n");
})()`
