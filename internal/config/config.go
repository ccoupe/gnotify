// Package config implements TOML configuration loading.
package config

import (
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Config is the top-level configuration structure.
type Config struct {
	Device  DeviceConfig  `toml:"device"`
	Display DisplayConfig `toml:"display"`
	MQTT    MQTTConfig    `toml:"mqtt"`
	HTTP    HTTPConfig    `toml:"http"`
	Queue   QueueConfig   `toml:"queue"`
	Idle    IdleConfig    `toml:"idle"`
}

// DeviceConfig holds device identification.
type DeviceConfig struct {
	Name string `toml:"name"`
}

// DisplayConfig holds display backend settings.
type DisplayConfig struct {
	Backend    string  `toml:"backend"`
	Title      string  `toml:"title"`
	Width      int     `toml:"width"`
	Height     int     `toml:"height"`
	FontName   string  `toml:"font_name"`
	FontHeight float32 `toml:"font_height"`
}

// MQTTConfig holds MQTT connection settings.
type MQTTConfig struct {
	Broker       string `toml:"broker"`
	ClientID     string `toml:"client_id"`
	TopicPrefix  string `toml:"topic_prefix"`
	DisplayTopic string `toml:"display_topic"`
	SubscribeSet bool   `toml:"subscribe_set_alias"`
}

// HTTPConfig holds HTTP server settings.
type HTTPConfig struct {
	Addr string `toml:"addr"`
}

// QueueConfig holds message queue settings.
type QueueConfig struct {
	MaxEntries           int `toml:"max_entries"`
	ExpirySeconds        int `toml:"expiry_seconds"`
	SchedulerIntervalSec int `toml:"scheduler_interval_seconds"`
}

// IdleConfig configures the screensaver shown while the queue is empty.
type IdleConfig struct {
	// Enabled turns the screensaver on. It is nil/true by default so an absent
	// [idle] section still shows the clock; set enabled = false to blank the
	// display instead when the queue is empty.
	Enabled *bool `toml:"enabled"`
	// DelaySec is how long the queue must be empty before the clock appears.
	DelaySec int `toml:"delay_seconds"`
	// DateFormat and TimeFormat are Go time reference-time layouts for the top
	// (date) and bottom (time) lines.
	DateFormat string `toml:"date_format"`
	TimeFormat string `toml:"time_format"`
}

// Load reads and parses a TOML configuration file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	cfg.applyDefaults()
	if cfg.Display.FontHeight <= 0 || math.IsNaN(float64(cfg.Display.FontHeight)) || math.IsInf(float64(cfg.Display.FontHeight), 0) {
		return nil, fmt.Errorf("display.font_height must be a finite positive number")
	}
	return &cfg, nil
}

// applyDefaults fills in zero-value fields with sane defaults.
func (c *Config) applyDefaults() {
	if c.Device.Name == "" {
		hostname, _ := os.Hostname()
		c.Device.Name = hostname + "_notify"
	}

	if c.Display.Backend == "" {
		c.Display.Backend = "console"
	}
	if c.Display.Title == "" {
		c.Display.Title = "gnotify"
	}
	if c.Display.Width == 0 {
		c.Display.Width = 800
	}
	if c.Display.Height == 0 {
		c.Display.Height = 600
	}
	c.Display.FontName = strings.TrimSpace(c.Display.FontName)
	if c.Display.FontHeight == 0 {
		c.Display.FontHeight = 96
	}

	if c.MQTT.Broker == "" {
		c.MQTT.Broker = "tcp://localhost:1883"
	}
	if c.MQTT.ClientID == "" {
		c.MQTT.ClientID = "gnotify_" + c.Device.Name
	}
	if c.MQTT.TopicPrefix == "" {
		c.MQTT.TopicPrefix = "homie"
	}
	if c.MQTT.DisplayTopic == "" {
		c.MQTT.DisplayTopic = "display/text"
	}

	if c.HTTP.Addr == "" {
		c.HTTP.Addr = "0.0.0.0:8080"
	}

	if c.Queue.MaxEntries == 0 {
		c.Queue.MaxEntries = 5
	}
	if c.Queue.ExpirySeconds == 0 {
		c.Queue.ExpirySeconds = 300
	}
	if c.Queue.SchedulerIntervalSec == 0 {
		c.Queue.SchedulerIntervalSec = 60
	}

	// The screensaver is on by default, kicking in two minutes after the queue
	// has been empty, rendering DD/MM over a 24-hour HH:MM. A nil Enabled flag
	// keeps that default; an explicit enabled = false disables it.
	if c.Idle.Enabled == nil {
		enabled := true
		c.Idle.Enabled = &enabled
	}
	if c.Idle.DelaySec <= 0 {
		c.Idle.DelaySec = 120
	}
	if c.Idle.DateFormat == "" {
		c.Idle.DateFormat = "02/01"
	}
	if c.Idle.TimeFormat == "" {
		c.Idle.TimeFormat = "15:04"
	}
}
