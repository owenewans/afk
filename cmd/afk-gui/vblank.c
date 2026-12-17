//go:build desktop

// A vblank source for WebKit on drivers that have none.
//
// WebKit paces its frames with drmWaitVBlank. NVIDIA's DRM driver does not
// implement it, so WebKit falls back to a 60 Hz sleep timer whatever the
// display runs at: on a 75 Hz screen every fifth frame is shown twice, which
// reads as stutter in any scroll. The executable's symbols are looked up
// before libdrm's, so this definition is the one libwebkitgtk calls. It asks
// the real function first and takes over only where the driver refuses; then
// a wait ends on the next tick of the window's frame clock, which the
// compositor drives at the real refresh rate.

#include <dlfcn.h>
#include <gtk/gtk.h>

// the stable layout of libdrm's drmVBlank, repeated here so that building
// does not need the libdrm headers
typedef union {
	struct {
		unsigned int type;
		unsigned int sequence;
		unsigned long signal;
	} request;
	struct {
		unsigned int type;
		unsigned int sequence;
		long tval_sec;
		long tval_usec;
	} reply;
} afk_vblank;

static GMutex lock;
static GCond cond;
static GtkWidget *widget;      // the web view; its frame clock is the display
static guint tick_id;          // the tick callback, while WebKit is drawing
static gboolean arming;
static guint64 ticks;
static gint64 last_tick;       // microseconds, monotonic
static gint64 last_wait;
static gint64 frame = 16667;   // one refresh in microseconds
static int emulate = -1;       // -1 not known yet, 0 the driver has vblank, 1 it has not

static void on_paint(GdkFrameClock *clock, gpointer data);
static int debug = -1; // AFK_VBLANK_DEBUG

static gboolean on_tick(GtkWidget *w, GdkFrameClock *clock, gpointer data) {
	gint64 now = g_get_monotonic_time();
	g_mutex_lock(&lock);
	ticks++;
	last_tick = now;
	// WebKit stopped waiting: let the frame clock rest
	gboolean rest = now - last_wait > 300000;
	if (rest) {
		tick_id = 0;
	}
	g_cond_broadcast(&cond);
	g_mutex_unlock(&lock);
	return rest ? G_SOURCE_REMOVE : G_SOURCE_CONTINUE;
}

static gboolean arm(gpointer data) {
	g_mutex_lock(&lock);
	arming = FALSE;
	if (widget != NULL && tick_id == 0) {
		GdkDisplay *display = gtk_widget_get_display(widget);
		GtkNative *native = gtk_widget_get_native(widget);
		GdkSurface *surface = native ? gtk_native_get_surface(native) : NULL;
		GdkMonitor *monitor = surface ? gdk_display_get_monitor_at_surface(display, surface) : NULL;
		if (monitor == NULL) {
			monitor = g_list_model_get_item(gdk_display_get_monitors(display), 0);
			if (monitor != NULL) {
				g_object_unref(monitor); // the display keeps it
			}
		}
		int mhz = monitor ? gdk_monitor_get_refresh_rate(monitor) : 0;
		if (mhz >= 24000 && mhz <= 1000000) {
			frame = 1000000000LL / mhz;
		}
		if (gtk_widget_get_mapped(widget)) {
			tick_id = gtk_widget_add_tick_callback(widget, on_tick, NULL, NULL);
			static gboolean counting;
			if (debug > 0 && !counting) {
				counting = TRUE;
				g_signal_connect(gtk_widget_get_frame_clock(widget), "paint", G_CALLBACK(on_paint), NULL);
			}
		}
	}
	g_mutex_unlock(&lock);
	return G_SOURCE_REMOVE;
}

static int painted;    // frames the window drew, for the report

static void on_paint(GdkFrameClock *clock, gpointer data) {
	g_atomic_int_inc(&painted);
}

// AFK_VBLANK_DEBUG=1 prints, every two seconds of drawing, how the waits
// ended (on a tick of the frame clock or on the timer) and how many frames
// the window drew.
static void report(gboolean on_tick_end, gint64 waited, gint64 now) {
	static gint64 since, total;
	static int by_tick, by_timer;
	if (debug <= 0) {
		return;
	}
	if (on_tick_end) {
		by_tick++;
	} else {
		by_timer++;
	}
	total += waited;
	if (since == 0) {
		since = now;
	}
	if (now - since >= 2000000) {
		int n = by_tick + by_timer;
		g_printerr("afk vblank: %d waits, %d on a tick, %d on the timer, %.2f ms each, frame %.2f ms, %d frames drawn in %.1f s\n",
			n, by_tick, by_timer, n ? total / 1000.0 / n : 0, frame / 1000.0,
			g_atomic_int_and(&painted, 0), (now - since) / 1e6);
		since = now;
		total = 0;
		by_tick = by_timer = 0;
	}
}

// afk_vblank_widget names the widget whose frame clock stands in for vblank,
// or NULL when the window is gone. Main thread only.
void afk_vblank_widget(GtkWidget *w) {
	g_mutex_lock(&lock);
	if (debug < 0) {
		debug = g_getenv("AFK_VBLANK_DEBUG") != NULL;
	}
	if (tick_id != 0 && widget != NULL) {
		gtk_widget_remove_tick_callback(widget, tick_id);
	}
	tick_id = 0;
	widget = w;
	g_mutex_unlock(&lock);
}

int drmWaitVBlank(int fd, afk_vblank *vbl) {
	static int (*real)(int, afk_vblank *);
	if (emulate != 1) {
		if (real == NULL) {
			real = (int (*)(int, afk_vblank *))dlsym(RTLD_NEXT, "drmWaitVBlank");
		}
		if (real != NULL) {
			int ret = real(fd, vbl);
			if (ret == 0 || emulate == 0) {
				emulate = 0;
				return ret;
			}
		}
		emulate = 1;
	}

	gint64 now = g_get_monotonic_time();
	g_mutex_lock(&lock);
	if (vbl->request.sequence != 0) {
		last_wait = now;
		if (tick_id == 0 && !arming && widget != NULL) {
			arming = TRUE;
			g_idle_add_full(G_PRIORITY_HIGH, arm, NULL, NULL);
		}
		// With ticks coming, wait for the next one and forgive a late frame.
		// Without them (hidden window, or none yet) keep time alone.
		static gint64 beat;
		gboolean live = tick_id != 0 && now - last_tick < 100000;
		if (beat < now - frame || beat > now + frame) {
			beat = now;
		}
		beat += frame; // a steady beat: the time spent drawing does not slow it
		gint64 until = live ? now + 4 * frame : beat;
		guint64 seen = ticks;
		while (ticks == seen) {
			if (!g_cond_wait_until(&cond, &lock, until)) {
				break;
			}
		}
		gint64 began = now;
		now = g_get_monotonic_time();
		report(ticks != seen, now - began, now);
	}
	guint64 n = ticks;
	g_mutex_unlock(&lock);

	vbl->reply.sequence = (unsigned int)n;
	vbl->reply.tval_sec = now / 1000000;
	vbl->reply.tval_usec = now % 1000000;
	return 0;
}
