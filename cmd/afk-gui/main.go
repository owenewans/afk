//go:build desktop

// Command afk-gui is the native GTK4 + WebKitGTK 6.0 window of the afk graphical client.
package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0
#cgo LDFLAGS: -rdynamic

#include <errno.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <gtk/gtk.h>
#include <webkit/webkit.h>

extern void goServeAsset(WebKitURISchemeRequest *req, char *path);
extern void goOnBridge(char *msg);
extern void goOnWindowClosed(void);
extern void afk_vblank_widget(GtkWidget *w);

static WebKitWebView *g_webview = NULL;
static GtkApplication *g_gtk_app = NULL;
static int g_self_test = 0;

static void fix_signal(int signum) {
	struct sigaction st;
	if (sigaction(signum, NULL, &st) < 0) return;
	if (st.sa_flags & SA_ONSTACK) return;
	st.sa_flags |= SA_ONSTACK;
	sigaction(signum, &st, NULL);
}

static void install_signal_handlers(void) {
#ifdef SIGCHLD
	fix_signal(SIGCHLD);
#endif
#ifdef SIGHUP
	fix_signal(SIGHUP);
#endif
#ifdef SIGINT
	fix_signal(SIGINT);
#endif
#ifdef SIGQUIT
	fix_signal(SIGQUIT);
#endif
#ifdef SIGABRT
	fix_signal(SIGABRT);
#endif
#ifdef SIGFPE
	fix_signal(SIGFPE);
#endif
#ifdef SIGTERM
	fix_signal(SIGTERM);
#endif
#ifdef SIGBUS
	fix_signal(SIGBUS);
#endif
#ifdef SIGSEGV
	fix_signal(SIGSEGV);
#endif
#ifdef SIGXCPU
	fix_signal(SIGXCPU);
#endif
#ifdef SIGXFSZ
	fix_signal(SIGXFSZ);
#endif
	// Never SIGUSR1: JavaScriptCore suspends threads with it for garbage
	// collection, and on an alternate signal stack it takes the suspension for
	// failed and retries forever, which freezes the window.
}

static gboolean fix_signals_timer(gpointer data) {
	install_signal_handlers();
	int *rem = (int *)data;
	(*rem)--;
	return (*rem <= 0) ? G_SOURCE_REMOVE : G_SOURCE_CONTINUE;
}

static void arm_signal_fix(void) {
	install_signal_handlers();
	int *rem = (int *)g_malloc(sizeof(int));
	*rem = 100;
	g_timeout_add_full(G_PRIORITY_DEFAULT, 50, fix_signals_timer, rem, g_free);
}

static const char *BRIDGE_JS =
"(() => {\n"
"  const pending = new Map();\n"
"  const listeners = {};\n"
"  let next = 1;\n"
"  let chain = Promise.resolve();\n"
"  const deliver = (lines) => {\n"
"    const fns = listeners.rpc || [];\n"
"    for (let i = 0; i < lines.length; i++) {\n"
"      for (let j = 0; j < fns.length; j++) fns[j](lines[i]);\n"
"    }\n"
"  };\n"
"  window.__afkReply = (id, ok, val) => {\n"
"    const p = pending.get(id);\n"
"    if (!p) return;\n"
"    pending.delete(id);\n"
"    if (ok) p.res(val); else p.rej(new Error(val || 'error'));\n"
"  };\n"
"  window.__afkEmit = (ev, data) => {\n"
"    for (const fn of listeners[ev] || []) fn(data);\n"
"  };\n"
"  window.__afkBatch = (lines) => {\n"
"    chain = chain.then(() => deliver(lines)).catch((e) => console.error(e));\n"
"  };\n"
"  window.__afkPull = (seq) => {\n"
"    chain = chain.then(() => fetch('afk://app/__blob/' + seq).then((r) => r.text()).then((line) => deliver([line]))).catch((e) => console.error(e));\n"
"  };\n"
"  const call = (fn, arg) => new Promise((res, rej) => {\n"
"    const id = next++;\n"
"    pending.set(id, { res, rej });\n"
"    window.webkit.messageHandlers.afk.postMessage(JSON.stringify({ id, fn, arg }));\n"
"  });\n"
"  window.runtime = {\n"
"    EventsOn(ev, fn) { (listeners[ev] = listeners[ev] || []).push(fn); },\n"
"    ClipboardSetText(text) { return call('clipboardSet', String(text)); },\n"
"    BrowserOpenURL(url) { return call('openURL', String(url)); },\n"
"  };\n"
"  window.go = {\n"
"    main: {\n"
"      App: {\n"
"        Connect: () => call('connect'),\n"
"        Send: (line) => call('send', String(line)),\n"
"        Session: () => call('session'),\n"
"        Theme: () => call('theme'),\n"
"        ClipboardPaste: () => call('paste'),\n"
"      },\n"
"    },\n"
"  };\n"
"})();\n";

static gboolean eval_idle(gpointer data) {
	char *script = (char *)data;
	if (g_webview != NULL) {
		webkit_web_view_evaluate_javascript(g_webview, script, -1, NULL, NULL, NULL, NULL, NULL);
	}
	free(script);
	return G_SOURCE_REMOVE;
}

static void schedule_js(const char *script) {
	g_idle_add(eval_idle, strdup(script));
}

static gboolean quit_idle(gpointer data) {
	if (g_gtk_app != NULL) {
		g_application_quit(G_APPLICATION(g_gtk_app));
	}
	return G_SOURCE_REMOVE;
}

static void schedule_quit(void) {
	g_idle_add(quit_idle, NULL);
}

static gboolean clip_idle(gpointer data) {
	char *text = (char *)data;
	if (g_webview != NULL) {
		GdkClipboard *cb = gtk_widget_get_clipboard(GTK_WIDGET(g_webview));
		if (cb != NULL) {
			gdk_clipboard_set_text(cb, text);
		}
	}
	free(text);
	return G_SOURCE_REMOVE;
}

static void schedule_clipboard_set(const char *text) {
	g_idle_add(clip_idle, strdup(text));
}

static void finish_uri_bytes(WebKitURISchemeRequest *req, const void *data, gsize len, const char *mime, int immutable) {
	GBytes *bytes = g_bytes_new(data, len);
	GInputStream *stream = g_memory_input_stream_new_from_bytes(bytes);
	WebKitURISchemeResponse *resp = webkit_uri_scheme_response_new(stream, (gint64)len);
	webkit_uri_scheme_response_set_status(resp, 200, "OK");
	webkit_uri_scheme_response_set_content_type(resp, mime);
	SoupMessageHeaders *hdrs = soup_message_headers_new(SOUP_MESSAGE_HEADERS_RESPONSE);
	soup_message_headers_append(hdrs, "Access-Control-Allow-Origin", "*");
	soup_message_headers_append(hdrs, "Cache-Control", immutable ? "public, max-age=31536000, immutable" : "no-store");
	webkit_uri_scheme_response_set_http_headers(resp, hdrs);
	webkit_uri_scheme_request_finish_with_response(req, resp);
	g_object_unref(resp);
	g_object_unref(stream);
	g_bytes_unref(bytes);
}

static void finish_uri_not_found(WebKitURISchemeRequest *req) {
	GError *err = g_error_new_literal(WEBKIT_NETWORK_ERROR, WEBKIT_NETWORK_ERROR_FILE_DOES_NOT_EXIST, "not found");
	webkit_uri_scheme_request_finish_error(req, err);
	g_error_free(err);
}

static void on_uri_scheme(WebKitURISchemeRequest *req, gpointer user_data) {
	const char *path = webkit_uri_scheme_request_get_path(req);
	goServeAsset(req, (char *)(path ? path : "/"));
}

static void on_script_message(WebKitUserContentManager *mgr, JSCValue *val, gpointer user_data) {
	char *s = jsc_value_to_string(val);
	if (s != NULL) {
		goOnBridge(s);
		g_free(s);
	}
}

static gboolean on_context_menu(WebKitWebView *view, WebKitContextMenu *menu, WebKitHitTestResult *hit, gpointer user_data) {
	return TRUE;
}

// Ctrl+wheel changes the interface scale. It is taken here, before the page
// sees it: a wheel listener in the page would make every scroll wait for
// JavaScript instead of running on WebKit's scrolling thread.
static gboolean on_zoom_scroll(GtkEventControllerScroll *ctl, double dx, double dy, gpointer user_data) {
	static double acc = 0;
	GdkModifierType mods = gtk_event_controller_get_current_event_state(GTK_EVENT_CONTROLLER(ctl));
	if (!(mods & GDK_CONTROL_MASK)) {
		return FALSE;
	}
	acc += dy;
	if (g_webview != NULL && (acc >= 1 || acc <= -1)) {
		webkit_web_view_evaluate_javascript(g_webview, acc < 0 ? "window.afkZoom&&window.afkZoom(1)" : "window.afkZoom&&window.afkZoom(-1)", -1, NULL, NULL, NULL, NULL, NULL);
		acc = 0;
	}
	return TRUE;
}

static gboolean on_close_request(GtkWindow *win, gpointer user_data) {
	afk_vblank_widget(NULL);
	g_webview = NULL;
	goOnWindowClosed();
	return FALSE;
}

static void on_activate(GtkApplication *gtk_app, gpointer user_data) {
	arm_signal_fix();

	GtkSettings *gset = gtk_settings_get_default();
	if (gset != NULL) {
		g_object_set(gset, "gtk-application-prefer-dark-theme", TRUE, NULL);
	}

	GtkWidget *win = gtk_application_window_new(gtk_app);
	gtk_window_set_title(GTK_WINDOW(win), "afk");
	gtk_window_set_default_size(GTK_WINDOW(win), 1280, 840);
	gtk_widget_set_size_request(win, 380, 460);

	WebKitWebView *view = WEBKIT_WEB_VIEW(webkit_web_view_new());
	g_webview = view;
	gtk_widget_set_hexpand(GTK_WIDGET(view), TRUE);
	gtk_widget_set_vexpand(GTK_WIDGET(view), TRUE);

	GdkRGBA bg = { 16.0 / 255.0, 16.0 / 255.0, 17.0 / 255.0, 1.0 };
	webkit_web_view_set_background_color(view, &bg);

	WebKitSettings *ws = webkit_web_view_get_settings(view);
	webkit_settings_set_hardware_acceleration_policy(ws, WEBKIT_HARDWARE_ACCELERATION_POLICY_ALWAYS);
	webkit_settings_set_enable_smooth_scrolling(ws, TRUE);
	webkit_settings_set_enable_page_cache(ws, FALSE);
	if (g_self_test) {
		webkit_settings_set_enable_write_console_messages_to_stdout(ws, TRUE);
	}

	WebKitUserContentManager *ucm = webkit_web_view_get_user_content_manager(view);
	WebKitUserScript *script = webkit_user_script_new(
		BRIDGE_JS,
		WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,
		WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START,
		NULL,
		NULL
	);
	webkit_user_content_manager_add_script(ucm, script);
	webkit_user_script_unref(script);

	g_signal_connect(ucm, "script-message-received::afk", G_CALLBACK(on_script_message), NULL);
	webkit_user_content_manager_register_script_message_handler(ucm, "afk", NULL);
	g_signal_connect(view, "context-menu", G_CALLBACK(on_context_menu), NULL);
	g_signal_connect(win, "close-request", G_CALLBACK(on_close_request), NULL);

	GtkEventController *zoom = gtk_event_controller_scroll_new(GTK_EVENT_CONTROLLER_SCROLL_VERTICAL);
	gtk_event_controller_set_propagation_phase(zoom, GTK_PHASE_CAPTURE);
	g_signal_connect(zoom, "scroll", G_CALLBACK(on_zoom_scroll), NULL);
	gtk_widget_add_controller(win, zoom);
	afk_vblank_widget(GTK_WIDGET(view));

	gtk_window_set_child(GTK_WINDOW(win), GTK_WIDGET(view));
	webkit_web_view_load_uri(view, "afk://app/index.html");
	if (!g_self_test) {
		gtk_window_present(GTK_WINDOW(win));
	} else {
		g_application_hold(G_APPLICATION(gtk_app));
	}
}

static int run_gtk4_app(int self_test) {
	g_self_test = self_test;
	g_set_prgname("afk");
	g_set_application_name("afk");
	gtk_window_set_default_icon_name("afk");

	WebKitWebContext *wctx = webkit_web_context_get_default();
	const char *cfg_dir = g_get_user_config_dir();
	if (cfg_dir != NULL) {
		webkit_web_context_add_path_to_sandbox(wctx, cfg_dir, TRUE);
	}
	const char *data_dir = g_get_user_data_dir();
	if (data_dir != NULL) {
		webkit_web_context_add_path_to_sandbox(wctx, data_dir, TRUE);
	}

	WebKitSecurityManager *sec = webkit_web_context_get_security_manager(wctx);
	webkit_security_manager_register_uri_scheme_as_secure(sec, "afk");
	webkit_security_manager_register_uri_scheme_as_cors_enabled(sec, "afk");
	webkit_web_context_register_uri_scheme(wctx, "afk", on_uri_scheme, NULL, NULL);

	g_gtk_app = gtk_application_new(NULL, G_APPLICATION_NON_UNIQUE);
	g_signal_connect(g_gtk_app, "activate", G_CALLBACK(on_activate), NULL);
	int status = g_application_run(G_APPLICATION(g_gtk_app), 0, NULL);
	g_object_unref(g_gtk_app);
	g_gtk_app = NULL;
	return status;
}
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/gui"
)

type App struct {
	paths    config.Paths
	assets   fs.FS
	session  string
	selfTest bool

	mu      sync.Mutex
	conn    net.Conn
	gen     int
	blobSeq int64
	blobs   map[int64][]byte
}

var app *App

func evalJS(script string) {
	cs := C.CString(script)
	defer C.free(unsafe.Pointer(cs))
	C.schedule_js(cs)
}

func replyJS(id int, ok bool, val any) {
	b, _ := json.Marshal(val)
	evalJS(fmt.Sprintf("window.__afkReply&&window.__afkReply(%d,%t,%s);", id, ok, string(b)))
}

func emitJS(ev string, val any) {
	eb, _ := json.Marshal(ev)
	vb, _ := json.Marshal(val)
	evalJS(fmt.Sprintf("window.__afkEmit&&window.__afkEmit(%s,%s);", string(eb), string(vb)))
}

func (a *App) storeBlob(raw []byte) int64 {
	cp := make([]byte, len(raw))
	copy(cp, raw)
	a.mu.Lock()
	a.blobSeq++
	id := a.blobSeq
	a.blobs[id] = cp
	a.mu.Unlock()
	return id
}

func (a *App) takeBlob(id int64) ([]byte, bool) {
	a.mu.Lock()
	b, ok := a.blobs[id]
	if ok {
		delete(a.blobs, id)
	}
	a.mu.Unlock()
	return b, ok
}

//export goServeAsset
func goServeAsset(req *C.WebKitURISchemeRequest, cpath *C.char) {
	p := strings.TrimPrefix(C.GoString(cpath), "/")
	if rest, ok := strings.CutPrefix(p, "__blob/"); ok {
		id, err := strconv.ParseInt(rest, 10, 64)
		if err != nil {
			C.finish_uri_not_found(req)
			return
		}
		data, ok := app.takeBlob(id)
		if !ok {
			C.finish_uri_not_found(req)
			return
		}
		cct := C.CString("application/json; charset=utf-8")
		defer C.free(unsafe.Pointer(cct))
		var ptr unsafe.Pointer
		if len(data) > 0 {
			ptr = unsafe.Pointer(&data[0])
		}
		C.finish_uri_bytes(req, ptr, C.gsize(len(data)), cct, 0)
		return
	}
	if p == "" {
		p = "index.html"
	}
	data, err := fs.ReadFile(app.assets, p)
	if err != nil {
		C.finish_uri_not_found(req)
		return
	}
	ct := mimeForExt(filepath.Ext(p))
	cct := C.CString(ct)
	defer C.free(unsafe.Pointer(cct))
	var ptr unsafe.Pointer
	if len(data) > 0 {
		ptr = unsafe.Pointer(&data[0])
	}
	C.finish_uri_bytes(req, ptr, C.gsize(len(data)), cct, 1)
}

func mimeForExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".woff2":
		return "font/woff2"
	case ".webmanifest":
		return "application/manifest+json"
	case ".png":
		return "image/png"
	}
	if mt := mime.TypeByExtension(ext); mt != "" {
		return mt
	}
	return "application/octet-stream"
}

type bridgeMsg struct {
	ID  int    `json:"id"`
	Fn  string `json:"fn"`
	Arg string `json:"arg"`
}

//export goOnBridge
func goOnBridge(cmsg *C.char) {
	raw := C.GoString(cmsg)
	go func() {
		var m bridgeMsg
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			return
		}
		switch m.Fn {
		case "connect":
			gen, err := app.Connect()
			if err != nil {
				replyJS(m.ID, false, err.Error())
				return
			}
			replyJS(m.ID, true, gen)
		case "send":
			if err := app.Send(m.Arg); err != nil {
				replyJS(m.ID, false, err.Error())
				return
			}
			replyJS(m.ID, true, nil)
			if app.selfTest && (strings.Contains(m.Arg, "session.attach") || (app.session == "" && strings.Contains(m.Arg, "session.list"))) {
				time.Sleep(350 * time.Millisecond)
				fmt.Println("afk-gui webview self-test: ok")
				C.schedule_quit()
			}
		case "session":
			replyJS(m.ID, true, app.session)
		case "theme":
			replyJS(m.ID, true, app.Theme())
		case "paste":
			replyJS(m.ID, true, app.ClipboardPaste())
		case "clipboardSet":
			cs := C.CString(m.Arg)
			C.schedule_clipboard_set(cs)
			C.free(unsafe.Pointer(cs))
			replyJS(m.ID, true, nil)
		case "openURL":
			if strings.HasPrefix(m.Arg, "https://") || strings.HasPrefix(m.Arg, "http://") {
				_ = exec.Command("xdg-open", m.Arg).Start()
			}
			replyJS(m.ID, true, nil)
		default:
			replyJS(m.ID, false, "unknown method: "+m.Fn)
		}
	}()
}

//export goOnWindowClosed
func goOnWindowClosed() {
	app.mu.Lock()
	if app.conn != nil {
		app.conn.Close()
		app.conn = nil
	}
	app.blobs = map[int64][]byte{}
	app.mu.Unlock()
}

const largePayloadThreshold = 64 << 10

func (a *App) Connect() (int, error) {
	c, err := gui.Dial(a.paths)
	if err != nil {
		return 0, err
	}
	a.mu.Lock()
	if a.conn != nil {
		a.conn.Close()
	}
	a.gen++
	gen := a.gen
	a.conn = c
	a.blobs = map[int64][]byte{}
	a.mu.Unlock()

	ch := make(chan []byte, 1024)
	go func() {
		gui.Lines(c, func(b []byte) error {
			cp := make([]byte, len(b))
			copy(cp, b)
			ch <- cp
			return nil
		})
		close(ch)
		c.Close()
	}()

	go func() {
		batch := make([]string, 0, 32)
		flush := func() {
			if len(batch) == 0 {
				return
			}
			b, _ := json.Marshal(batch)
			evalJS("window.__afkBatch&&window.__afkBatch(" + string(b) + ");")
			batch = batch[:0]
		}
		var timer *time.Timer
		var tick <-chan time.Time
		stopTick := func() {
			if timer != nil {
				timer.Stop()
			}
			tick = nil
		}
		for {
			select {
			case raw, ok := <-ch:
				if !ok {
					stopTick()
					flush()
					emitJS("closed", gen)
					return
				}
				if len(raw) > largePayloadThreshold {
					stopTick()
					flush()
					seq := a.storeBlob(raw)
					evalJS(fmt.Sprintf("window.__afkPull&&window.__afkPull(%d);", seq))
					continue
				}
				batch = append(batch, string(raw))
				if len(batch) >= 64 {
					stopTick()
					flush()
				} else if tick == nil {
					if timer == nil {
						timer = time.NewTimer(8 * time.Millisecond)
					} else {
						timer.Reset(8 * time.Millisecond)
					}
					tick = timer.C
				}
			case <-tick:
				tick = nil
				flush()
			}
		}
	}()

	return gen, nil
}

func (a *App) Theme() string {
	b, _ := os.ReadFile(filepath.Join(a.paths.Home, "theme.json"))
	return string(b)
}

func (a *App) Send(line string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conn == nil {
		return errors.New("connection closed")
	}
	_, err := a.conn.Write([]byte(line + "\n"))
	return err
}

func main() {
	runtime.LockOSThread()
	if os.Getenv("AFK_FORCE_SHM") == "" {
		os.Unsetenv("WEBKIT_DISABLE_DMABUF_RENDERER")
	}
	// GTK now prefers its Vulkan renderer, which cannot take WebKit's frames
	// from the NVIDIA driver as they are and copies every one through the CPU:
	// two busy cores for a scroll. The GL renderer shows them directly.
	if _, ok := os.LookupEnv("GSK_RENDERER"); !ok {
		os.Setenv("GSK_RENDERER", "gl")
	}
	if _, ok := os.LookupEnv("WEBKIT_SKIA_USE_LINEAR_TILE_TEXTURES"); !ok {
		os.Setenv("WEBKIT_SKIA_USE_LINEAR_TILE_TEXTURES", "0")
	}
	var sid string
	var selfTest bool
	for _, arg := range os.Args[1:] {
		if arg == "--self-test" {
			selfTest = true
		} else if sid == "" {
			sid = arg
		}
	}
	if bin := chromiumPath(); bin != "" {
		os.Exit(runChromium(bin, sid, selfTest))
	}
	app = &App{
		paths:    config.NewPaths(),
		assets:   gui.Assets(),
		session:  sid,
		selfTest: selfTest,
		blobs:    map[int64][]byte{},
	}
	st := C.int(0)
	if selfTest {
		st = 1
		go func() {
			time.Sleep(6 * time.Second)
			fmt.Fprintln(os.Stderr, "afk-gui self-test timed out")
			os.Exit(2)
		}()
	}
	if code := int(C.run_gtk4_app(st)); code != 0 {
		os.Exit(code)
	}
}
