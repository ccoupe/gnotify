// Package mqtt implements the MQTT transport adapter.
package mqtt

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"github.com/allhat/gnotify/internal/model"
	"github.com/allhat/gnotify/internal/store"
)

// Config holds MQTT connection and topic settings.
type Config struct {
	Broker       string
	ClientID     string
	DeviceName   string // used in the topic path
	TopicPrefix  string // default "homie"
	DisplayTopic string // default "display/text"
	SubscribeSet bool   // subscribe to legacy /set alias
}

// Client wraps a paho MQTT client and a store.
type Client struct {
	store  *store.Store
	cfg    Config
	client mqtt.Client
	logger *slog.Logger
}

// New creates a new MQTT client. It does not connect.
func New(st *store.Store, cfg Config) *Client {
	if cfg.TopicPrefix == "" {
		cfg.TopicPrefix = "homie"
	}
	if cfg.DisplayTopic == "" {
		cfg.DisplayTopic = "display/text"
	}
	return &Client{
		store:  st,
		cfg:    cfg,
		logger: slog.Default().With("component", "mqtt"),
	}
}

// Connect dials the broker and subscribes to the display topics.
func (c *Client) Connect(ctx context.Context) error {
	opts := mqtt.NewClientOptions()
	opts.AddBroker(c.cfg.Broker)
	opts.SetClientID(c.cfg.ClientID)
	// QoS 0 is used per-subscription (see subscribe).
	// Clean session, no persistent state.
	opts.SetCleanSession(true)
	// Auto-reconnect.
	opts.SetAutoReconnect(true)

	opts.SetOnConnectHandler(func(_ mqtt.Client) {
		c.logger.Info("mqtt connected, subscribing")
		c.subscribe()
	})
	opts.SetConnectionLostHandler(func(_ mqtt.Client, err error) {
		c.logger.Warn("mqtt connection lost", "err", err)
	})
	opts.SetReconnectingHandler(func(_ mqtt.Client, _ *mqtt.ClientOptions) {
		c.logger.Info("mqtt reconnecting")
	})

	c.client = mqtt.NewClient(opts)

	token := c.client.Connect()
	if token.Wait() && token.Error() != nil {
		return token.Error()
	}

	// The OnConnectHandler already subscribes on first connect.
	// Graceful disconnect on context cancellation.
	go func() {
		<-ctx.Done()
		c.logger.Info("mqtt disconnecting")
		c.client.Disconnect(1000)
	}()

	return nil
}

// subscribe sets up the MQTT subscriptions.
func (c *Client) subscribe() {
	topic := c.cfg.TopicPrefix + "/" + c.cfg.DeviceName + "/" + c.cfg.DisplayTopic
	token := c.client.Subscribe(topic, 0, c.onMessage)
	if token.Wait() && token.Error() != nil {
		c.logger.Error("mqtt subscribe failed", "topic", topic, "err", token.Error())
	} else {
		c.logger.Info("mqtt subscribed", "topic", topic)
	}

	// Legacy /set alias.
	if c.cfg.SubscribeSet {
		setTopic := topic + "/set"
		token = c.client.Subscribe(setTopic, 0, c.onMessage)
		if token.Wait() && token.Error() != nil {
			c.logger.Error("mqtt subscribe (legacy) failed", "topic", setTopic, "err", token.Error())
		} else {
			c.logger.Info("mqtt subscribed (legacy)", "topic", setTopic)
		}
	}
}

// onMessage is the paho message handler.
func (c *Client) onMessage(_ mqtt.Client, msg mqtt.Message) {
	payload := msg.Payload()

	// Try JSON first.
	var p model.Payload
	if err := json.Unmarshal(payload, &p); err == nil && p.Text != "" {
		c.store.Push(p.Text, "mqtt")
		c.logger.Debug("mqtt accepted JSON notification", "topic", msg.Topic())
		return
	}

	// Fall back to plain text.
	text := strings.TrimSpace(string(payload))
	if text != "" {
		c.store.Push(text, "mqtt")
		c.logger.Debug("mqtt accepted plain text notification", "topic", msg.Topic())
	}
}
