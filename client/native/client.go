package native

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rotisserie/eris"
	"golang.org/x/exp/slog"
	"golang.org/x/net/websocket"

	"github.com/CyCoreSystems/ari/v6"
	"github.com/CyCoreSystems/ari/v6/rid"
	"github.com/CyCoreSystems/ari/v6/stdbus"
)

// Options describes the options for connecting to
// a native Asterisk ARI server.
type Options struct {
	// Application is the the name of this ARI application
	Application string

	// URL is the root URL of the ARI server (asterisk box).
	// Default to http://localhost:8088/ari
	URL string

	// WebsocketURL is the URL for ARI Websocket events.
	// Defaults to the events directory of URL, with a protocol of ws.
	// Usually ws://localhost:8088/ari/events.
	WebsocketURL string

	// WebsocketOrigin is the origin to report for the websocket connection.
	// Defaults to http://localhost/
	WebsocketOrigin string

	// Username for ARI authentication
	Username string

	// Password for ARI authentication
	Password string

	// Allow subscribe to all events in Asterisk Server
	SubscribeAll bool

	// Logger provides a logger which should be used for this client.
	Logger *slog.Logger

	// HTTPClient sends ARI REST requests. When nil, a client using the package
	// RequestTimeout is created.
	HTTPClient *http.Client
}

// ConnectWithContext creates and connects a new Client to Asterisk ARI.
// Providing a Context allows the caller to control the lifetime of the connection.
func ConnectWithContext(ctx context.Context, opts *Options) (ari.Client, error) {
	c := New(opts)

	err := c.ConnectWithContext(ctx)
	if err != nil {
		return c, err
	}

	info, err := c.Asterisk().Info(nil)
	if err != nil {
		return c, err
	}

	c.node.Store(info.SystemInfo.EntityID)

	return c, err
}

// Connect creates and connects a new Client to Asterisk ARI.
func Connect(opts *Options) (ari.Client, error) {
	c := New(opts)

	err := c.Connect()
	if err != nil {
		return c, err
	}

	info, err := c.Asterisk().Info(nil)
	if err != nil {
		return c, err
	}

	c.node.Store(info.SystemInfo.EntityID)

	return c, err
}

// New creates a new ari.Client.  This function should not be used directly unless you need finer control.
// nolint: gocyclo
func New(opts *Options) *Client {
	if opts == nil {
		opts = new(Options)
	}

	// Make sure we have an Application defined
	if opts.Application == "" {
		if os.Getenv("ARI_APPLICATION") != "" {
			opts.Application = os.Getenv("ARI_APPLICATION")
		} else {
			opts.Application = rid.New("")
		}
	}

	if opts.URL == "" {
		if os.Getenv("ARI_URL") != "" {
			opts.URL = os.Getenv("ARI_URL")
		} else {
			opts.URL = "http://localhost:8088/ari"
		}
	}

	if opts.WebsocketURL == "" {
		if os.Getenv("ARI_WSURL") != "" {
			opts.WebsocketURL = os.Getenv("ARI_WSURL")
		} else {
			opts.WebsocketURL = "ws://localhost:8088/ari/events"
		}
	}

	if opts.WebsocketOrigin == "" {
		if os.Getenv("ARI_WSORIGIN") != "" {
			opts.WebsocketOrigin = os.Getenv("ARI_WSORIGIN")
		} else {
			opts.WebsocketOrigin = "http://localhost/"
		}
	}

	if opts.Username == "" {
		opts.Username = os.Getenv("ARI_USERNAME")
	}

	if opts.Password == "" {
		opts.Password = os.Getenv("ARI_PASSWORD")
	}

	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewTextHandler(io.Discard,
			&slog.HandlerOptions{Level: slog.LevelError}))
	}

	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: RequestTimeout}
	}

	return &Client{
		appName:    opts.Application,
		Options:    opts,
		httpClient: httpClient,
	}
}

// Client describes a native ARI client, which connects directly to an Asterisk HTTP-based ARI service.
type Client struct {
	appName string

	// node is the Asterisk entity ID stamped onto keys (atomic: written by the
	// listener and by Connect while callers read it through stamp).
	node atomic.Value

	// opts are the configuration options for the client
	Options *Options

	// WSConfig describes the configuration for the websocket connection to Asterisk, from which events will be received.
	WSConfig *websocket.Config

	// connected is a flag indicating whether the Client is connected to
	// Asterisk; atomic because Close and the listener goroutine both write it
	// while Connected reads it (#194).
	connected atomic.Bool

	// Bus the event bus for the Client
	bus ari.Bus

	// httpClient is the reusable HTTP client on which commands to Asterisk are sent
	httpClient *http.Client

	cancelMu sync.Mutex
	cancel   context.CancelFunc
}

// ApplicationName returns the client's ARI Application name
func (c *Client) ApplicationName() string {
	return c.appName
}

// nodeID returns the Asterisk entity ID stamped onto keys, empty when the
// client has not reached an Asterisk yet.
func (c *Client) nodeID() string {
	node, _ := c.node.Load().(string)
	return node
}

// Connected indicates whether the websocket is connected
func (c *Client) Connected() bool {
	return c.connected.Load()
}

// Close shuts down the ARI client
func (c *Client) Close() {
	c.Bus().Close()

	c.cancelMu.Lock()
	cancel := c.cancel
	c.cancelMu.Unlock()
	if cancel != nil {
		cancel()
	}

	c.connected.Store(false)
}

// Application returns the ARI Application accessors for this client
func (c *Client) Application() ari.Application {
	return &Application{c}
}

// Asterisk returns the ARI Asterisk accessors for this client
func (c *Client) Asterisk() ari.Asterisk {
	return &Asterisk{c}
}

// Bridge returns the ARI Bridge accessors for this client
func (c *Client) Bridge() ari.Bridge {
	return &Bridge{c}
}

// Bus returns the Bus accessors for this client
func (c *Client) Bus() ari.Bus {
	return c.bus
}

// Channel returns the ARI Channel accessors for this client
func (c *Client) Channel() ari.Channel {
	return &Channel{c}
}

// DeviceState returns the ARI DeviceState accessors for this client
func (c *Client) DeviceState() ari.DeviceState {
	return &DeviceState{c}
}

// Endpoint returns the ARI Endpoint accessors for this client
func (c *Client) Endpoint() ari.Endpoint {
	return &Endpoint{c}
}

// LiveRecording returns the ARI LiveRecording accessors for this client
func (c *Client) LiveRecording() ari.LiveRecording {
	return &LiveRecording{c}
}

// Mailbox returns the ARI Mailbox accessors for this client
func (c *Client) Mailbox() ari.Mailbox {
	return &Mailbox{c}
}

// Playback returns the ARI Playback accessors for this client
func (c *Client) Playback() ari.Playback {
	return &Playback{c}
}

// Sound returns the ARI Sound accessors for this client
func (c *Client) Sound() ari.Sound {
	return &Sound{c}
}

// StoredRecording returns the ARI StoredRecording accessors for this client
func (c *Client) StoredRecording() ari.StoredRecording {
	return &StoredRecording{c}
}

// TextMessage returns the ARI TextMessage accessors for this client
func (c *Client) TextMessage() ari.TextMessage {
	return &TextMessage{c}
}

func (c *Client) createWSConfig() (err error) {
	// Construct the websocket connection url
	v := url.Values{}

	v.Set("app", c.Options.Application)

	if c.Options.SubscribeAll {
		v.Set("subscribeAll", "true")
	}

	wsurl := c.Options.WebsocketURL + "?" + v.Encode()

	// Construct a websocket config
	c.WSConfig, err = websocket.NewConfig(wsurl, c.Options.WebsocketOrigin)
	if err != nil {
		return eris.Wrap(err, "Failed to construct websocket config")
	}

	// Add the authorization header
	c.WSConfig.Header.Set("Authorization", "Basic "+basicAuth(c.Options.Username, c.Options.Password))

	return nil
}

// ConnectWithContext sets up and maintains and a websocket connection to Asterisk, passing any received events to the Bus
// Providing a Context allows the caller to control the lifetime of the connection.
func (c *Client) ConnectWithContext(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	c.cancelMu.Lock()
	c.cancel = cancel
	c.cancelMu.Unlock()

	if c.connected.Load() {
		cancel()
		return eris.New("already connected")
	}

	if c.Options.Username == "" {
		cancel()
		return eris.New("no username found")
	}

	if c.Options.Password == "" {
		cancel()
		return eris.New("no password found")
	}

	// Construct the websocket config, if we don't already have one
	if c.WSConfig == nil {
		if err := c.createWSConfig(); err != nil {
			cancel()
			return eris.Wrap(err, "failed to create websocket configuration")
		}
	}

	// Make sure the bus is set up
	c.bus = stdbus.New()

	// Setup and listen on the websocket
	wg := new(sync.WaitGroup)

	wg.Add(1)

	go c.listen(ctx, wg)

	wg.Wait()

	return nil
}

// Connect sets up and maintains and a websocket connection to Asterisk, passing any received events to the Bus
func (c *Client) Connect() error {
	return c.ConnectWithContext(context.Background())
}

func (c *Client) SetLogger(logger *slog.Logger) {
	if logger != nil {
		c.Options.Logger = logger
	}
}

func (c *Client) listen(ctx context.Context, wg *sync.WaitGroup) {
	var signalUp sync.Once

	for {
		// Exit if our context has been closed
		if ctx.Err() != nil {
			if wg != nil {
				signalUp.Do(wg.Done)
			}

			return
		}

		// Dial Asterisk
		ws, err := websocket.DialConfig(c.WSConfig)
		if err != nil {
			c.Options.Logger.Error("failed to connect to Asterisk", "error", err)
			time.Sleep(time.Second)

			continue
		}

		info, err := c.Asterisk().Info(nil)
		if err != nil {
			c.Options.Logger.Error("failed to get info from Asterisk", "error", err)

			time.Sleep(time.Second)

			continue
		}

		// Stamp the node the connection actually reached. The old guard
		// (c.node != "") meant a client that never had a node set never got
		// one from the listener either (#194).
		if id := info.SystemInfo.EntityID; id != "" && c.node.Load() != id {
			c.node.Store(id)
		}

		// We are connected
		c.connected.Store(true)

		// Signal that we are connected (the first time only)
		if wg != nil {
			signalUp.Do(wg.Done)
		}

		// Wait for context closure or read error
		select {
		case <-ctx.Done():
		case err = <-c.wsRead(ws):
			c.Options.Logger.Error("read failure on websocket", "error", err)

			c.connected.Store(false)

			time.Sleep(10 * time.Millisecond)
		}

		// Make sure our websocket connection is closed before looping
		c.connected.Store(false)

		err = ws.Close()
		if err != nil {
			c.Options.Logger.Debug("failed to close websocket", "error", err)
		}
	}
}

// wsRead loops for the duration of a websocket connection,
// reading messages, decoding them to events, and passing
// them to the event bus.
func (c *Client) wsRead(ws *websocket.Conn) chan error {
	errChan := make(chan error, 1)

	go func() {
		for {
			var data []byte

			err := websocket.Message.Receive(ws, &data)
			if err != nil {
				errChan <- eris.Wrap(err, "failed to receive websocket message")
				return
			}

			e, err := ari.DecodeEvent(data)
			if err != nil {
				c.Options.Logger.Error("failed to decode websocket message to event", "error", err)
				// if decode fails, continue to next message, we can't process nil ari.Event anyway
				continue
			}

			c.bus.Send(e)
		}
	}()

	return errChan
}

// stamp imprints the node metadata onto the given Key
func (c *Client) stamp(key *ari.Key) *ari.Key {
	if key == nil {
		key = &ari.Key{}
	}

	ret := *key
	ret.App = c.appName
	if node, ok := c.node.Load().(string); ok {
		ret.Node = node
	}

	return &ret
}

// basicAuth (stolen from net/http/client.go) creates a basic authentication header
func basicAuth(username, password string) string {
	auth := username + ":" + password
	return base64.StdEncoding.EncodeToString([]byte(auth))
}
