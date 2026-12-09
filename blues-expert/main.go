package main

import (
	"encoding/json"
	"flag"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"note-mcp/blues-expert/lib"

	"github.com/joho/godotenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// mcpEndpointPath is the canonical Streamable HTTP endpoint for the MCP server.
const mcpEndpointPath = "/expert/mcp"

var (
	envFilePath string
	logLevel    string
)

func init() {
	flag.StringVar(&envFilePath, "env", "", "Path to .env file to load environment variables")
	flag.StringVar(&logLevel, "log-level", "info", "Log level (trace, debug, info, warn, error, fatal, panic)")
}

// panicRecoveryMiddleware wraps an HTTP handler with panic recovery
func panicRecoveryMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Error().
					Interface("error", err).
					Str("path", r.URL.Path).
					Str("method", r.Method).
					Msg("Panic recovered in HTTP handler")

				// Return a 500 error to the client
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				errorResponse := map[string]any{
					"error": map[string]any{
						"code":    -32603,
						"message": "Internal server error: panic recovered",
					},
				}
				json.NewEncoder(w).Encode(errorResponse)
			}
		}()
		next(w, r)
	}
}

// statusRecorder captures the response status for logRejectedRequests. It
// forwards Flush and Unwrap so SSE streaming keeps working through it.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 && code >= http.StatusOK {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Flush() {
	_ = http.NewResponseController(r.ResponseWriter).Flush()
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// logRejectedRequests logs MCP requests that end in a 4xx or 5xx response,
// including rejections made inside the SDK (e.g. 415 for a missing
// Content-Type, 403 for a foreign Host header, 404 for an expired session).
func logRejectedRequests(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w}
		next(rec, r)
		if rec.status < http.StatusBadRequest {
			return
		}
		level := zerolog.WarnLevel
		if rec.status >= http.StatusInternalServerError {
			level = zerolog.ErrorLevel
		}
		log.WithLevel(level).
			Str("method", r.Method).
			Str("path", r.URL.Path).
			Int("status", rec.status).
			Str("host", r.Host).
			Str("content_type", r.Header.Get("Content-Type")).
			Str("user_agent", r.UserAgent()).
			Bool("has_session", r.Header.Get("Mcp-Session-Id") != "").
			Msg("MCP request rejected")
	}
}

// servePublicSSEStream answers a session-less GET to the MCP endpoint with an
// open (keep-alive only) SSE stream, returning 200 instead of the go-sdk's
// default 405 "GET requires an active session".
//
// Why: some MCP clients — notably the claude.ai custom-connector flow — probe
// the endpoint with a session-less GET and treat the SDK's 405 as "this server
// requires authentication", then attempt an OAuth registration that fails
// because this server is public. Public reference servers (e.g. DeepWiki)
// answer a session-less GET with an open SSE stream, which clients accept as a
// public endpoint. This shim mirrors that behaviour.
//
// It only affects a session-less GET on the MCP endpoint. POST, DELETE, and
// session-scoped GET (the transport paths real clients and Claude Code use) are
// untouched and still handled by the SDK. No server->client messages are sent
// here — there is no session to attach them to — so this stream only carries
// keep-alive comments until the client disconnects.
func servePublicSSEStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// serverInstructions is sent to clients at initialization.
const serverInstructions = "This MCP server provides expert guidance on building with the Blues Notecard: writing Notecard firmware, checking Notecard API requests, and searching the Blues documentation. " +
	"When writing firmware, start with the 'firmware_entrypoint' tool, and validate every Notecard request you write with the 'api_validate' tool. Otherwise, use the 'docs_search' tool to search the Blues documentation. " +
	"It pairs well with the optional Notehub MCP server (https://mcp.notehub.io/mcp), which works with the user's own Notehub projects. " +
	"Once firmware is sending Notes, use Notehub MCP, if it's connected, to confirm they reach Notehub; it can also find a project's ProductUID and manage devices, routes and environment variables. " +
	"If it isn't connected, carry on without it and suggest that the user add it."

// newServer creates the MCP server and registers its tools.
func newServer(logger *slog.Logger) *mcp.Server {
	impl := &mcp.Implementation{
		Name:       "Blues Expert MCP",
		Title:      "Blues Expert",
		Version:    serverVersion(),
		WebsiteURL: "https://dev.blues.io/tools-and-sdks/generative-ai-tools/blues-expert-mcp/",
	}
	s := mcp.NewServer(impl, &mcp.ServerOptions{
		Instructions: serverInstructions,
		Logger:       logger,
	})

	mcp.AddTool(s, CreateFirmwareEntrypointTool(), lib.HandleFirmwareEntrypointTool)
	mcp.AddTool(s, CreateFirmwareBestPracticesTool(), lib.HandleFirmwareBestPracticesTool)
	mcp.AddTool(s, CreateAPIValidateTool(), lib.HandleAPIValidateTool)
	mcp.AddTool(s, CreateAPIDocsTool(), lib.HandleAPIDocsTool)
	mcp.AddTool(s, CreateDocsSearchTool(), lib.HandleDocsSearchTool)

	return s
}

func main() {
	flag.Parse()

	// Initialize logger with specified log level
	lib.InitLogger(logLevel)

	// Load environment variables from .env file if specified
	if envFilePath != "" {
		log.Info().Str("path", envFilePath).Msg("Loading environment variables")
		err := godotenv.Load(envFilePath)
		if err != nil {
			log.Warn().Err(err).Str("path", envFilePath).Msg("Failed to load .env file")
		}
	}

	// Initialize the session manager used by lib.TrackSession (this also starts
	// its cleanup loop). Tool handlers panic if it isn't initialized.
	lib.NewSessionManager()

	// Route the MCP SDK's warnings and errors through zerolog (its Info lines
	// are per-session lifecycle chatter)
	sdkLogger := lib.NewSlogLogger(slog.LevelWarn)

	s := newServer(sdkLogger)

	// Send initial startup log
	log.Info().Str("version", serverVersion()).Msg("Blues Expert MCP server starting...")

	// Get port from environment variable (AppRunner provides this)
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080" // Default fallback for local development
	}

	// Create a custom HTTP multiplexer to handle both MCP and additional endpoints
	mux := http.NewServeMux()

	// Health check endpoint (AWS)
	mux.HandleFunc("/expert/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// The SDK's DNS rebinding protection rejects requests that arrive over
	// loopback with a non-localhost Host header (e.g. via a local tunnel).
	// MCP_DISABLE_LOCALHOST_PROTECTION=1 turns it off without a code change.
	disableLocalhostProtection := os.Getenv("MCP_DISABLE_LOCALHOST_PROTECTION") == "1"
	if disableLocalhostProtection {
		log.Warn().Msg("DNS rebinding (localhost) protection is disabled")
	}

	// Create StreamableHTTPHandler for MCP requests. The session timeout keeps
	// abandoned sessions from accumulating in memory; only POSTs count as
	// activity, and a client returning after it expires gets a 404 and must
	// re-initialize.
	httpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return s
	}, &mcp.StreamableHTTPOptions{
		DisableLocalhostProtection: disableLocalhostProtection,
		SessionTimeout:             lib.SessionIdleTimeout,
		Logger:                     sdkLogger,
	})

	// Route MCP server requests to /expert/ path with panic recovery.
	//
	// Public-server shim: answer a session-less GET to the MCP endpoint with an
	// open SSE stream rather than letting the SDK return 405 (see
	// servePublicSSEStream for why). POST, DELETE, and session-scoped GET — the
	// transport paths real MCP clients and Claude Code use — are untouched and
	// delegated to the SDK.
	mux.HandleFunc("/expert/", panicRecoveryMiddleware(logRejectedRequests(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == mcpEndpointPath && r.Header.Get("Mcp-Session-Id") == "" {
			servePublicSSEStream(w, r)
			return
		}
		httpHandler.ServeHTTP(w, r)
	})))

	log.Info().Str("port", port).Msg("Starting HTTP server")
	log.Info().Msg("MCP server available at /expert/")
	log.Info().Msg("Health check at /expert/health")

	// Start HTTP server with our custom multiplexer
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal().Err(err).Msg("Failed to start HTTP server")
	}
}
