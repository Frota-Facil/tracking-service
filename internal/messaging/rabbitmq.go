package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"sync"

	"github.com/Frota-Facil/tracking-service/internal/handlers"
	amqp "github.com/rabbitmq/amqp091-go"
)

type RabbitMQConfig struct {
	Host       string
	Port       string
	User       string
	Password   string
	Exchange   string
	RoutingKey string
	Logger     *slog.Logger
}

type RabbitMQPublisher struct {
	mu         sync.Mutex
	conn       *amqp.Connection
	channel    *amqp.Channel
	cfg        RabbitMQConfig
	exchange   string
	logger     *slog.Logger
	routingKey string
}

func NewRabbitMQPublisher(cfg RabbitMQConfig) (*RabbitMQPublisher, error) {
	publisher := &RabbitMQPublisher{
		cfg:        cfg,
		exchange:   cfg.Exchange,
		logger:     cfg.Logger,
		routingKey: cfg.RoutingKey,
	}

	if publisher.logger == nil {
		publisher.logger = slog.Default()
	}

	if err := publisher.connectLocked(); err != nil {
		return nil, err
	}

	return publisher, nil
}

func (p *RabbitMQPublisher) connectLocked() error {
	p.logger.Info(
		"connecting to rabbitmq",
		"host", p.cfg.Host,
		"port", p.cfg.Port,
		"user", p.cfg.User,
		"exchange", p.cfg.Exchange,
		"routing_key", p.cfg.RoutingKey,
	)

	conn, channel, err := openRabbitMQChannel(p.cfg)
	if err != nil {
		p.logger.Error(
			"rabbitmq setup failed",
			"host", p.cfg.Host,
			"port", p.cfg.Port,
			"user", p.cfg.User,
			"exchange", p.cfg.Exchange,
			"routing_key", p.cfg.RoutingKey,
			"error", err,
		)
		return err
	}

	p.conn = conn
	p.channel = channel

	p.logger.Info(
		"rabbitmq publisher ready",
		"host", p.cfg.Host,
		"port", p.cfg.Port,
		"exchange", p.exchange,
		"routing_key", p.routingKey,
	)

	return nil
}

func openRabbitMQChannel(cfg RabbitMQConfig) (*amqp.Connection, *amqp.Channel, error) {
	conn, err := amqp.Dial(amqpURL(cfg))
	if err != nil {
		return nil, nil, fmt.Errorf("connect to rabbitmq: %w", err)
	}

	channel, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("open rabbitmq channel: %w", err)
	}

	err = channel.ExchangeDeclare(
		cfg.Exchange,
		"topic",
		true,
		false,
		false,
		false,
		nil,
	)

	if err != nil {
		_ = channel.Close()
		_ = conn.Close()
		return nil, nil, fmt.Errorf("declare rabbitmq exchange %q: %w", cfg.Exchange, err)
	}

	return conn, channel, nil
}

func (p *RabbitMQPublisher) PublishTracking(ctx context.Context, message handlers.TrackingMessage) error {
	body, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("marshal tracking message: %w", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.channel == nil || p.conn == nil || p.conn.IsClosed() {
		p.logger.Error(
			"rabbitmq publisher is disconnected before publish",
			"exchange", p.exchange,
			"routing_key", p.routingKey,
		)
		if err := p.reconnectLocked(); err != nil {
			return err
		}
	}

	err = p.publishLocked(ctx, body)
	if err == nil {
		return nil
	}

	p.logger.Error(
		"rabbitmq publish failed",
		"exchange", p.exchange,
		"routing_key", p.routingKey,
		"route_id", message.RouteID,
		"error", err,
	)

	if reconnectErr := p.reconnectLocked(); reconnectErr != nil {
		return fmt.Errorf("publish tracking message: %w; reconnect failed: %v", err, reconnectErr)
	}

	err = p.publishLocked(ctx, body)
	if err != nil {
		p.logger.Error(
			"rabbitmq publish failed after reconnect",
			"exchange", p.exchange,
			"routing_key", p.routingKey,
			"route_id", message.RouteID,
			"error", err,
		)
		return fmt.Errorf("publish tracking message after reconnect: %w", err)
	}

	p.logger.Info(
		"rabbitmq publish recovered after reconnect",
		"exchange", p.exchange,
		"routing_key", p.routingKey,
		"route_id", message.RouteID,
	)

	return nil
}

func (p *RabbitMQPublisher) publishLocked(ctx context.Context, body []byte) error {
	return p.channel.PublishWithContext(
		ctx,
		p.exchange,
		p.routingKey,
		false,
		false,
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Body:         body,
		},
	)
}

func (p *RabbitMQPublisher) Close() error {
	if p == nil {
		return nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	return p.closeLocked()
}

func (p *RabbitMQPublisher) reconnectLocked() error {
	p.closeLocked()

	if err := p.connectLocked(); err != nil {
		return fmt.Errorf("reconnect rabbitmq publisher: %w", err)
	}

	return nil
}

func (p *RabbitMQPublisher) closeLocked() error {
	var firstErr error

	if p.channel != nil {
		if err := p.channel.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		p.channel = nil
	}

	if p.conn != nil {
		if err := p.conn.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		p.conn = nil
	}

	return firstErr
}

func amqpURL(cfg RabbitMQConfig) string {
	return (&url.URL{
		Scheme: "amqp",
		User:   url.UserPassword(cfg.User, cfg.Password),
		Host:   fmt.Sprintf("%s:%s", cfg.Host, cfg.Port),
		Path:   "/",
	}).String()
}
