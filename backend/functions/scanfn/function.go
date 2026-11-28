// Package scanfn es la Cloud Function (segunda generación) que ejecuta la tarea
// media.scan. Eventarc la activa con cada mensaje del topic de escaneo; la
// entrega es "al menos una vez", así que todo el flujo es idempotente.
package scanfn

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/DiegoMunevar2007/Proyecto-1-Cloud.git/queue"
	"github.com/DiegoMunevar2007/Proyecto-1-Cloud.git/scanner"
	"github.com/DiegoMunevar2007/Proyecto-1-Cloud.git/storage"
	"github.com/DiegoMunevar2007/Proyecto-1-Cloud.git/utils"
	"github.com/cloudevents/sdk-go/v2/event"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// EntryPoint es el nombre con el que Terraform registra la función.
const EntryPoint = "ScanMedia"

// messagePublishedData es el cuerpo del evento
// google.cloud.pubsub.topic.v1.messagePublished.
type messagePublishedData struct {
	Message struct {
		Data        []byte            `json:"data"`
		Attributes  map[string]string `json:"attributes"`
		MessageID   string            `json:"messageId"`
		PublishTime time.Time         `json:"publishTime"`
	} `json:"message"`
}

var (
	mu  sync.Mutex
	svc *scanner.Service
	// build es sustituible en pruebas.
	build = newService
)

// service reutiliza las conexiones entre invocaciones de la instancia. Solo se
// guarda un arranque correcto: si falla, la siguiente entrega lo vuelve a
// intentar. Con error puede devolver un servicio parcial (solo base de datos).
func service(ctx context.Context) (*scanner.Service, error) {
	mu.Lock()
	defer mu.Unlock()
	if svc != nil {
		return svc, nil
	}
	s, err := build(ctx)
	if err != nil {
		return s, err
	}
	svc = s
	return svc, nil
}

// newService abre Cloud SQL, Cloud Storage y Pub/Sub. Si falla algo posterior a
// la base de datos devuelve además un servicio que solo permite MarkFailed.
func newService(context.Context) (*scanner.Service, error) {
	db, err := gorm.Open(postgres.Open(utils.GetPostgresDSN()), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("pool postgres: %w", err)
	}
	maxConns := utils.GetEnvInt("POSTGRES_MAX_OPEN_CONNS", 1)
	sqlDB.SetMaxOpenConns(maxConns)
	sqlDB.SetMaxIdleConns(maxConns)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)
	partial := &scanner.Service{DB: db}

	store, err := storage.NewClient()
	if err != nil {
		return partial, fmt.Errorf("storage: %w", err)
	}
	qc, err := queue.NewClient(context.Background())
	if err != nil {
		return partial, fmt.Errorf("pubsub: %w", err)
	}
	return &scanner.Service{
		DB:       db,
		Store:    store,
		Queue:    qc,
		ClamHost: utils.GetEnv("CLAMAV_HOST", "clamav:3310"),
	}, nil
}

// closeDB libera el pool de un servicio parcial que no se va a reutilizar.
func closeDB(s *scanner.Service) {
	if s == nil || s.DB == nil {
		return
	}
	if sqlDB, err := s.DB.DB(); err == nil {
		_ = sqlDB.Close()
	}
}

// ScanMedia procesa un mensaje del topic de escaneo.
//
// Contrato de reintentos (retry_policy = RETRY): devolver error provoca una
// reentrega; devolver nil confirma el mensaje. Los fallos permanentes y los
// eventos que agotaron su ventana se confirman para no entrar en un bucle.
func ScanMedia(ctx context.Context, e event.Event) error {
	var data messagePublishedData
	if err := e.DataAs(&data); err != nil {
		log.Printf("scanfn: evento inválido id=%s: %v", e.ID(), err)
		return nil
	}
	msg := data.Message
	if msg.Attributes["type"] != queue.TypeMediaScan {
		log.Printf("scanfn: tipo ignorado %q message_id=%s", msg.Attributes["type"], msg.MessageID)
		return nil
	}
	payload, err := queue.Decode[queue.ScanPayload](msg.Data)
	if err != nil {
		log.Printf("scanfn: payload inválido message_id=%s: %v", msg.MessageID, err)
		return nil
	}

	s, err := service(ctx)
	if err != nil {
		defer closeDB(s)
		log.Printf("scanfn: servicio no disponible message_id=%s: %v", msg.MessageID, err)
		return giveUpIfExpired(s, payload, msg.MessageID, msg.PublishTime, err)
	}
	return process(ctx, s, payload, msg.MessageID, msg.PublishTime)
}

// giveUpIfExpired aplica la ventana de reintentos a un fallo transitorio. Dentro
// de la ventana devuelve el error (reentrega). Vencida, marca el recurso como
// fallido y confirma; si no puede persistirlo, sigue reintentando.
func giveUpIfExpired(s *scanner.Service, p queue.ScanPayload, messageID string, published time.Time, cause error) error {
	maxAge := utils.GetEnvDuration("SCAN_MAX_EVENT_AGE", time.Hour)
	if published.IsZero() || maxAge <= 0 || time.Since(published) <= maxAge {
		return cause
	}
	if s == nil || s.DB == nil {
		return cause
	}
	log.Printf("scanfn: sin reintentos message_id=%s resource=%d tras %s: %v", messageID, p.ResourceID, maxAge, cause)
	if err := s.MarkFailed(p.ResourceID); err != nil {
		log.Printf("scanfn: no se pudo marcar fallo resource=%d: %v", p.ResourceID, err)
		return err
	}
	return nil
}

// process aplica la política de reintentos sobre un servicio ya construido.
func process(ctx context.Context, s *scanner.Service, p queue.ScanPayload, messageID string, published time.Time) error {
	log.Printf("scanfn: scan recibido message_id=%s resource=%d", messageID, p.ResourceID)

	err := s.Handle(ctx, p)
	switch {
	case err == nil:
		log.Printf("scanfn: tarea completada message_id=%s resource=%d", messageID, p.ResourceID)
		return nil
	case scanner.IsPermanent(err):
		log.Printf("scanfn: error permanente confirmado message_id=%s: %v", messageID, err)
		return nil
	default:
		log.Printf("scanfn: tarea falló message_id=%s resource=%d: %v", messageID, p.ResourceID, err)
		return giveUpIfExpired(s, p, messageID, published, err)
	}
}
